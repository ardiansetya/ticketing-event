package dto

type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,min=8,max=72"` // bcrypt ignores bytes past 72
	Role     string `json:"role" binding:"required,oneof=buyer organizer"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Session is the login result. The refresh token never goes in the body: the controller sets it as
// an httpOnly cookie so page scripts (and any XSS) cannot read it.
type Session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"-"`
	User         User   `json:"user"`
}
