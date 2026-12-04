package model

// TagValue is one entry of a tag's predefined-value dictionary (the values the
// prompt offers for a tag and the tag page edits). It is a different thing from
// TagGroupTag.TagValue, the value recorded on one file's tag association: the two
// are independent, and filing an association never writes this dictionary.
type TagValue struct {
	ValueID uint   `gorm:"primaryKey;column:value_id" json:"value_id"`
	TagID   uint   `gorm:"column:tag_id;not null;uniqueIndex:idx_tag_value" json:"tag_id"`
	Value   string `gorm:"column:value;size:200;not null;uniqueIndex:idx_tag_value" json:"value"`
	Tag     Tag    `gorm:"foreignKey:TagID;references:TagID" json:"tag"`
}

func (TagValue) TableName() string {
	return "tag_values"
}
