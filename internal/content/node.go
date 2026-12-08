package content

import (
	"fmt"
	"math"
	"regexp"
	"slices"

	"go.yaml.in/yaml/v3"
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// element 是帶有位置資訊的 YAML 節點。讀值失敗時記錄錯誤並回傳零值。
type element struct {
	l    *loader
	file string
	path string // 欄位路徑，例如 [0].moves[1].skill
	node *yaml.Node
}

func (e element) fail(format string, args ...any) {
	where := fmt.Sprintf("%s:%d", e.file, e.node.Line)
	if e.path != "" {
		where += ": " + e.path
	}
	e.l.errs = append(e.l.errs, fmt.Errorf("%s: %s", where, fmt.Sprintf(format, args...)))
}

// resolved 展開 YAML 別名。
func (e element) resolved() *yaml.Node {
	if e.node.Kind == yaml.AliasNode {
		return e.node.Alias
	}
	return e.node
}

// list 回傳清單元素；不是清單時回傳 nil，空清單回傳非 nil 的空 slice。
func (e element) list() []element {
	n := e.resolved()
	if n.Kind != yaml.SequenceNode {
		e.fail("必須是清單")
		return nil
	}
	out := make([]element, len(n.Content))
	for i, c := range n.Content {
		out[i] = element{l: e.l, file: e.file, path: fmt.Sprintf("%s[%d]", e.path, i), node: c}
	}
	return out
}

func (e element) object() *object {
	n := e.resolved()
	if n.Kind != yaml.MappingNode {
		e.fail("必須是欄位對應（key: value）")
		return nil
	}
	o := &object{element: e, fields: map[string]*yaml.Node{}, used: map[string]bool{}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if _, ok := o.fields[key.Value]; ok {
			o.child(key.Value, key).fail("欄位重複")
			continue
		}
		o.fields[key.Value] = value
		o.keys = append(o.keys, key)
	}
	return o
}

func (e element) str() string {
	n := e.resolved()
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" || n.Value == "" {
		e.fail("必須是非空字串")
		return ""
	}
	return n.Value
}

func (e element) attackType() AttackType {
	s := e.str()
	if s == "" {
		return ""
	}
	if !slices.Contains(attackTypes, AttackType(s)) {
		e.fail("未知的攻擊屬性 %q（可用 %s、%s、%s）", s, Slash, Pierce, Blunt)
		return ""
	}
	return AttackType(s)
}

// targetType 讀取招式的作用範圍。
func (o *object) targetType(key string) TargetType {
	s := TargetType(o.str(key))
	if s != "" && s != Single && s != Area {
		o.failField(key, "未知的範圍 %q（可用 %s、%s）", s, Single, Area)
		return ""
	}
	return s
}

// object 是 YAML 的欄位對應。所有讀取的欄位都是必填。
type object struct {
	element
	keys   []*yaml.Node
	fields map[string]*yaml.Node
	used   map[string]bool
}

func (o *object) child(key string, node *yaml.Node) element {
	p := key
	if o.path != "" {
		p = o.path + "." + key
	}
	return element{l: o.l, file: o.file, path: p, node: node}
}

func (o *object) field(key string) (element, bool) {
	o.used[key] = true
	n, ok := o.fields[key]
	if !ok {
		// 缺欄位時行號指向所屬的物件。
		o.child(key, o.node).fail("缺少必填欄位")
		return element{}, false
	}
	return o.child(key, n), true
}

// failField 回報已存在欄位的值有誤。
func (o *object) failField(key, format string, args ...any) {
	o.child(key, o.fields[key]).fail(format, args...)
}

// done 回報沒有被讀取的欄位，避免打錯字的欄位被默默忽略。
func (o *object) done() {
	for _, k := range o.keys {
		if !o.used[k.Value] {
			o.child(k.Value, k).fail("未知的欄位")
		}
	}
}

func (o *object) str(key string) string {
	e, ok := o.field(key)
	if !ok {
		return ""
	}
	return e.str()
}

func (o *object) id(key string) string {
	s := o.str(key)
	if s != "" && !idPattern.MatchString(s) {
		o.failField(key, "ID %q 只能使用小寫英文、數字與底線，且以英文開頭", s)
		return ""
	}
	return s
}

func (o *object) attackType(key string) AttackType {
	e, ok := o.field(key)
	if !ok {
		return ""
	}
	return e.attackType()
}

// integer 讀取不小於 minimum 的整數。
func (e element) integer(minimum int) (int, bool) {
	n := e.resolved()
	var v int
	if n.Tag != "!!int" || n.Decode(&v) != nil || v < minimum {
		e.fail("必須是不小於 %d 的整數", minimum)
		return 0, false
	}
	return v, true
}

// integer 讀取不小於 minimum 的整數。
func (o *object) integer(key string, minimum int) int {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	v, _ := e.integer(minimum)
	return v
}

// number 讀取不小於 0 的有限數字。
func (o *object) number(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v >= 0 && v <= math.MaxFloat64) {
		e.fail("必須是不小於 0 的數字")
		return 0
	}
	return v
}

// chance 讀取大於 0、不超過 1 的機率。
func (o *object) chance(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	// 以肯定條件判斷，讓 .nan 也視為錯誤。
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v > 0 && v <= 1) {
		e.fail("必須是大於 0、不超過 1 的數字")
		return 0
	}
	return v
}

// ratio 讀取 0 到 1 的比例（含兩端）。
func (o *object) ratio(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v >= 0 && v <= 1) {
		e.fail("必須是 0 到 1 的數字")
		return 0
	}
	return v
}

// positive 讀取大於 0 的有限數字。
func (o *object) positive(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v > 0 && v <= math.MaxFloat64) {
		e.fail("必須是大於 0 的數字")
		return 0
	}
	return v
}

// boolean 讀取 true 或 false。
func (o *object) boolean(key string) bool {
	e, ok := o.field(key)
	if !ok {
		return false
	}
	n := e.resolved()
	var v bool
	if n.Tag != "!!bool" || n.Decode(&v) != nil {
		e.fail("必須是 true 或 false")
		return false
	}
	return v
}

func (o *object) object(key string) *object {
	e, ok := o.field(key)
	if !ok {
		return nil
	}
	return e.object()
}

func (o *object) list(key string) []element {
	e, ok := o.field(key)
	if !ok {
		return nil
	}
	return e.list()
}

// optionalInteger 讀取不小於 minimum 的整數；欄位可以省略，省略時為 0。
func (o *object) optionalInteger(key string, minimum int) int {
	if !o.has(key) {
		return 0
	}
	return o.integer(key, minimum)
}

// optionalBoolean 讀取 true 或 false；欄位可以省略，省略時為 false。
func (o *object) optionalBoolean(key string) bool {
	if !o.has(key) {
		return false
	}
	return o.boolean(key)
}

// optionalObject 讀取欄位對應；欄位可以省略，省略時回傳 nil。
func (o *object) optionalObject(key string) *object {
	if !o.has(key) {
		return nil
	}
	return o.object(key)
}

// optionalList 讀取清單；欄位可以省略，省略時回傳 nil。
func (o *object) optionalList(key string) []element {
	if !o.has(key) {
		return nil
	}
	return o.list(key)
}

// openRatio 讀取大於 0、小於 1 的數字。
func (o *object) openRatio(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v > 0 && v < 1) {
		e.fail("必須是大於 0、小於 1 的數字")
		return 0
	}
	return v
}

// multiplier 讀取大於 1 的有限倍率。
func (o *object) multiplier(key string) float64 {
	e, ok := o.field(key)
	if !ok {
		return 0
	}
	n := e.resolved()
	var v float64
	if (n.Tag != "!!int" && n.Tag != "!!float") || n.Decode(&v) != nil || !(v > 1 && v <= math.MaxFloat64) {
		e.fail("必須是大於 1 的數字")
		return 0
	}
	return v
}

// has 回報欄位是否出現在資料中。
func (o *object) has(key string) bool {
	_, ok := o.fields[key]
	return ok
}

// optionalRatio 讀取 0 到 1 的比例；省略時為 0。
func (o *object) optionalRatio(key string) float64 {
	if !o.has(key) {
		return 0
	}
	return o.ratio(key)
}

// optionalChance 讀取大於 0、不超過 1 的機率；欄位可以省略，省略時為 0。
func (o *object) optionalChance(key string) float64 {
	if !o.has(key) {
		return 0
	}
	return o.chance(key)
}
