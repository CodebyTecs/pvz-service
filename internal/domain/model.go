package domain

import "time"

type Role string

const (
	RoleEmployee  Role = "employee"
	RoleModerator Role = "moderator"
)

type City string

const (
	CityMoscow          City = "Москва"
	CitySaintPetersburg City = "Санкт-Петербург"
	CityKazan           City = "Казань"
)

type ProductType string

const (
	ProductElectronics ProductType = "электроника"
	ProductClothing    ProductType = "одежда"
	ProductShoes       ProductType = "обувь"
)

type ReceptionStatus string

const (
	ReceptionInProgress ReceptionStatus = "in_progress"
	ReceptionClose      ReceptionStatus = "close"
)

type User struct {
	ID           string
	Email        string
	PasswordHash string
	Role         Role
}

type PVZ struct {
	ID               string
	RegistrationDate time.Time
	City             City
}

type Reception struct {
	ID       string
	DateTime time.Time
	PVZID    string
	Status   ReceptionStatus
}

type Product struct {
	ID          string
	DateTime    time.Time
	Type        ProductType
	ReceptionID string
}

type ReceptionWithProducts struct {
	Reception Reception
	Products  []Product
}

type PVZReport struct {
	PVZ        PVZ
	Receptions []ReceptionWithProducts
}
