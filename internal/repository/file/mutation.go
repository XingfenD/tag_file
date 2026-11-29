package file

import (
	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

type CreateOperation struct {
	repo *Repository
	file model.File
	cols []string
}

func (r *Repository) Create() *CreateOperation {
	return &CreateOperation{repo: r}
}

func (op *CreateOperation) SetPath(v string) *CreateOperation {
	op.cols = append(op.cols, "file_path")
	op.file.FilePath = v
	return op
}

func (op *CreateOperation) SetName(v string) *CreateOperation {
	op.cols = append(op.cols, "file_name")
	op.file.FileName = v
	return op
}

func (op *CreateOperation) SetSize(v int64) *CreateOperation {
	op.cols = append(op.cols, "file_size")
	op.file.FileSize = v
	return op
}

func (op *CreateOperation) SetType(v string) *CreateOperation {
	op.cols = append(op.cols, "file_type")
	op.file.FileType = v
	return op
}

func (op *CreateOperation) Exec() (*model.File, error) {
	if len(op.cols) > 0 {
		err := op.repo.db.Select(op.cols).Create(&op.file).Error
		return &op.file, err
	}
	err := op.repo.db.Create(&op.file).Error
	return &op.file, err
}

const batchSize = 100

func (r *Repository) CreateBatch(files []model.File) error {
	for i := 0; i < len(files); i += batchSize {
		end := i + batchSize
		if end > len(files) {
			end = len(files)
		}
		if err := r.db.Create(files[i:end]).Error; err != nil {
			return err
		}
	}
	return nil
}

type UpdateOperation struct {
	repo *Repository
	file *model.File
	cols []string
}

func (r *Repository) Update(file *model.File) *UpdateOperation {
	return &UpdateOperation{repo: r, file: file}
}

func (op *UpdateOperation) SetFilePath(v string) *UpdateOperation {
	op.cols = append(op.cols, "file_path")
	op.file.FilePath = v
	return op
}

func (op *UpdateOperation) SetFileName(v string) *UpdateOperation {
	op.cols = append(op.cols, "file_name")
	op.file.FileName = v
	return op
}

func (op *UpdateOperation) SetFileSize(v int64) *UpdateOperation {
	op.cols = append(op.cols, "file_size")
	op.file.FileSize = v
	return op
}

func (op *UpdateOperation) SetTagDone(v bool) *UpdateOperation {
	op.cols = append(op.cols, "tag_done")
	op.file.TagDone = v
	return op
}

func (op *UpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.file).Error
	}
	return op.repo.db.Model(op.file).Select(op.cols).Updates(*op.file).Error
}

func (r *Repository) IncrementTagCnt(fileID uint, delta int) error {
	return r.db.Model(&model.File{}).Where("file_id = ?", fileID).
		UpdateColumn("tag_cnt", gorm.Expr("MAX(tag_cnt + ?, 0)", delta)).Error
}

type DeleteOperation struct {
	repo *Repository
	id   *uint
}

func (r *Repository) Delete() *DeleteOperation {
	return &DeleteOperation{repo: r}
}

func (op *DeleteOperation) ByID(id uint) *DeleteOperation {
	op.id = &id
	return op
}

func (op *DeleteOperation) Exec() error {
	return op.repo.db.Delete(&model.File{}, *op.id).Error
}
