package constant

// Rune budgets for model columns; SQLite does not enforce gorm size tags.
const (
	NameMaxRunes  = 100
	ValueMaxRunes = 200
)

const (
	// Search query limits; /api/search/schema publishes the first three to the UI.
	SearchMaxDepth            = 8
	SearchMaxTerms            = 128
	SearchMaxRows             = 512
	SearchRequestBodyMaxBytes = 1 << 20
)

// TagDepthLimit bounds parent-chain walks for tag paths and prompt rendering.
const TagDepthLimit = 20
