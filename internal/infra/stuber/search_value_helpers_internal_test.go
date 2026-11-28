package stuber

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKeyVariations(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		key  string
		want []string
	}{
		{key: "key1", want: []string{"key1"}},
		{key: "user_name", want: []string{"user_name", "userName"}},
		{key: "userName", want: []string{"userName", "user_name"}},
		{key: "URLValue", want: []string{"URLValue", "u_r_l_value"}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()

			var dst [3]string
			require.Equal(t, tc.want, keyVariations(tc.key, &dst))
		})
	}
}
