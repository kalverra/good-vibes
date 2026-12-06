package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeRejectsInheritWithNothingBelow(t *testing.T) {
	t.Parallel()
	_, err := merge([]source{{
		def:    Origin{Layer: LayerDefault},
		values: map[string]any{"implement.review_context": []any{ReviewContextInherit}},
	}}, []string{"implement.review_context"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "default: implement.review_context lists @inherit")
	assert.Contains(t, err.Error(), "no lower layer sets a list to inherit")
}

func TestMergeExtendsReviewContextFromLayerBelow(t *testing.T) {
	t.Parallel()
	result, err := merge([]source{
		{
			def:    Origin{Layer: LayerDefault},
			values: map[string]any{"implement.review_context": []any{ReviewContextDefault}},
		},
		{
			def: Origin{Layer: LayerUser, File: "config.toml"},
			values: map[string]any{
				"implement.review_context": []any{ReviewContextInherit, "~/mine.md"},
			},
		},
	}, []string{"implement.review_context"})

	require.NoError(t, err)
	assert.Equal(t, []string{ReviewContextDefault, "~/mine.md"}, result.values["implement.review_context"])
	assert.Equal(t, []Origin{
		{Layer: LayerDefault},
		{Layer: LayerUser, File: "config.toml"},
	}, result.listOrigins["implement.review_context"])
}
