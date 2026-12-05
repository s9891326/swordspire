package combat

import "math"

// StrengthWeight 是傷害公式中每點力量提供的攻擊力。
const StrengthWeight = 2

// DamageInput 是傷害公式的各項因子。倍率類欄位不適用時填 1。
type DamageInput struct {
	WeaponAttack int
	Strength     int
	Multiplier   float64 // 招式倍率
	Affinity     float64 // 屬性相剋
	Break        float64 // 破綻加成
	Critical     float64 // 暴擊
	Variance     float64 // 浮動
	Defense      int     // 目標防禦
}

// Damage 依需求的傷害公式計算：乘算結果扣除防禦後四捨五入，最低為 1。
func Damage(in DamageInput) int {
	base := float64(in.WeaponAttack + in.Strength*StrengthWeight)
	// float64() 強制先捨入乘積，避免部分架構合併乘減而讓結果不同。
	raw := float64(base * in.Multiplier * in.Affinity * in.Break * in.Critical * in.Variance)
	return max(1, int(math.Round(raw-float64(in.Defense))))
}
