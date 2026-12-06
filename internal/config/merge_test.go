package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/review"
)

func TestMergeRejectsInheritWithNothingBelow(t *testing.T) {
	t.Parallel()
	_, err := merge([]source{{
		def:    Origin{Layer: LayerDefault},
		values: map[string]any{"implement.review_context": []any{review.Inherit}},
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
			values: map[string]any{"implement.review_context": []any{review.Default}},
		},
		{
			def: Origin{Layer: LayerUser, File: "config.toml"},
			values: map[string]any{
				"implement.review_context": []any{review.Inherit, "~/mine.md"},
			},
		},
	}, []string{"implement.review_context"})

	require.NoError(t, err)
	assert.Equal(t, []string{review.Default, "~/mine.md"}, result.values["implement.review_context"])
	assert.Equal(t, []Origin{
		{Layer: LayerDefault},
		{Layer: LayerUser, File: "config.toml"},
	}, result.listOrigins["implement.review_context"])
}
