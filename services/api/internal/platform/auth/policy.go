package auth

import "github.com/atlas-commerce/api/internal/modules/identity/domain"

// Permission is a (resource:action) capability string.
type Permission string

const (
	PermProductWrite   Permission = "product:write"
	PermInventoryWrite Permission = "inventory:write"
	PermInventoryRead  Permission = "inventory:read"
	PermOrderRead      Permission = "order:read"
	PermOrderWrite     Permission = "order:write"
	PermFraudRead      Permission = "fraud:read"
	PermReturnWrite    Permission = "return:write"
	PermPromotionWrite Permission = "promotion:write"
	PermAnalyticsRead  Permission = "analytics:read"
	PermAuditRead      Permission = "audit:read"
	PermUserManage     Permission = "user:manage"
)

// policy maps each role to its granted permissions. super_admin is granted all
// permissions implicitly in Can(). This is the single source of RBAC truth.
var policy = map[domain.Role]map[Permission]bool{
	domain.RoleOperationsMgr: set(
		PermProductWrite, PermInventoryRead, PermInventoryWrite,
		PermOrderRead, PermOrderWrite, PermFraudRead, PermReturnWrite,
		PermPromotionWrite, PermAnalyticsRead, PermAuditRead,
	),
	domain.RoleWarehouseMgr: set(
		PermInventoryRead, PermInventoryWrite, PermOrderRead, PermOrderWrite,
	),
	domain.RoleStoreManager: set(
		PermProductWrite, PermInventoryRead, PermOrderRead, PermAnalyticsRead, PermPromotionWrite,
	),
	domain.RoleCustomerSupport: set(
		PermOrderRead, PermReturnWrite, PermFraudRead,
	),
	domain.RoleCustomer: set(), // storefront-only; no admin permissions
}

// Can reports whether a role holds a permission. super_admin can do anything.
func Can(role domain.Role, p Permission) bool {
	if role == domain.RoleSuperAdmin {
		return true
	}
	perms, ok := policy[role]
	return ok && perms[p]
}

func set(ps ...Permission) map[Permission]bool {
	m := make(map[Permission]bool, len(ps))
	for _, p := range ps {
		m[p] = true
	}
	return m
}
