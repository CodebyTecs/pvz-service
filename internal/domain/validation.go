package domain

func IsAllowedCity(city City) bool {
	switch city {
	case CityMoscow, CitySaintPetersburg, CityKazan:
		return true
	default:
		return false
	}
}

func IsAllowedProductType(t ProductType) bool {
	switch t {
	case ProductElectronics, ProductClothing, ProductShoes:
		return true
	default:
		return false
	}
}

func IsAllowedRole(role Role) bool {
	return role == RoleEmployee || role == RoleModerator
}
