package tenancy

import "github.com/google/uuid"

func ValidSlug(slug string) bool { return slugPattern.MatchString(slug) }

// CredentialsFromEnvironment never falls back between production and local custody.
func CredentialsFromEnvironment(lookup func(string) string) (Credentials, error) {
	vault, dir := lookup("TENANT_KEYVAULT_URL"), lookup("TENANT_CREDENTIALS_DIR")
	production, namespace := lookup("TENANT_VPS_CUSTODY_DIR"), lookup("TENANT_VPS_CUSTODY_ID")
	count := 0
	for _, source := range []string{vault, dir, production} {
		if source != "" {
			count++
		}
	}
	if count != 1 || (production == "" && namespace != "") {
		return nil, ErrInvalid
	}
	if production != "" {
		id, err := uuid.Parse(namespace)
		if lookup("APP_ENV") != "production" || err != nil || id == uuid.Nil || id.String() != namespace {
			return nil, ErrInvalid
		}
		return NewNativeFiles(production, id)
	}
	if dir != "" {
		return NewDevelopmentFiles(dir, lookup("APP_ENV") == "development")
	}
	return NewVault(vault, lookup("AZURE_CLIENT_ID"))
}
