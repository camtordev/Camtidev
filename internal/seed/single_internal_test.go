package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-03.2: the code says which tables have one row for each user: a second one broke the home page of Unify Store.
// Asking for a row by more than its user says nothing.
func TestDAT03_2_OneRowForEachUser(t *testing.T) {
	dir := t.TempDir()
	for name, code := range map[string]string{
		"views.py": "w = Wishlist.objects.get_or_create(user=self.request.user)[0]\n" +
			"p = get_object_or_404(UserProfile, user=request.user)\nCartItem.objects.get(user=u, product=p)\n",
		"User.php": "return $this->hasOne(Company::class);\nreturn $this->hasMany(\\App\\Models\\Order::class);",
		"user.rb":  "  has_one :company_address\n  has_many :posts\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
	}

	single := singleTable(dir)

	for table, want := range map[string]bool{"STORE_wishlist": true, "accounts_userprofile": true, "companies": true,
		"company_addresses": true, "STORE_cartitem": false, "orders": false, "posts": false,
		"STORE_wishlist_products": false} {
		assert.Equal(t, want, single(table), table)
	}
}
