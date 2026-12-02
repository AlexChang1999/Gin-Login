package repository

import (
	adminAuthRepo "github.com/AlexChang1999/admin-auth-go/src/repository/adminAuth"
)

type Repo struct {
	AdminAuth adminAuthRepo.IRepo
}

func New() *Repo {
	return &Repo{
		AdminAuth: adminAuthRepo.NewRepo(),
	}
}
