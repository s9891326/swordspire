package gateway

import "context"

// 閘道中斷連線時使用的關閉碼。1000 開頭的意義同 WebSocket（RFC 6455），其餘為自訂。
const (
	StatusGoingAway       = 1001 // 閘道關閉
	StatusUnsupportedData = 1003 // 收到非文字訊息
	StatusPolicyViolation = 1008 // 訊息過於頻繁或接收太慢
	// StatusReplaced 表示同一帳號有了新連線。
	StatusReplaced = 4001
	// StatusLoggedOut 表示這次登入已登出。
	StatusLoggedOut = 4002
)

// Conn 是一條雙向、依序且可靠的文字訊息連線。
// Read 由單一 goroutine 呼叫，其他方法可由多個 goroutine 同時呼叫。
type Conn interface {
	// Read 等待下一則訊息；連線中斷或 ctx 結束時回傳錯誤。
	// 收到非文字訊息時由實作以 StatusUnsupportedData 中斷並回傳錯誤。
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, data []byte) error
	// Ping 確認對方仍有回應。
	Ping(ctx context.Context) error
	// Close 告知對方原因後中斷連線，並讓 Read 返回。
	Close(code int, reason string) error
	// CloseNow 立即中斷連線，不通知對方。
	CloseNow() error
}
