package auth

import "github.com/Eganathan/sethu/internal/store"

// The owner's key belongs to no project, so it sees them all.
const (
	OwnerName   = "owner"
	OwnerScope  = "owner"
	ownerScopes = "events.read,events.write,jobs.read,jobs.run,ops.read,owner"
)

// RotateOwner makes a new owner key and stops every older one.
func RotateOwner(st *store.Store) (string, error) {
	plain, hash := NewAPIKey()
	if err := st.CreateKey(store.APIKey{Name: OwnerName, Scopes: ownerScopes, KeyHash: hash}); err != nil {
		return "", err
	}
	return plain, st.RevokeOthers(OwnerName, "", hash)
}
