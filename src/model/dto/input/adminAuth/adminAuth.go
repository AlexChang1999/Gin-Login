package adminAuth

type AdminLoginReq struct {
	Account  string `json:"account" binding:"required" example:"admin01"`        // 前後空白會先去掉再查詢
	Password string `json:"password" binding:"required" example:"your-password"` // 不去空白，原樣比對
}
