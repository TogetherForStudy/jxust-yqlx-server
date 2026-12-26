package services

import (
	"context"
	"errors"
	"math/rand/v2"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type DictionaryService struct {
	db  *gorm.DB
	ids readSnapshot[uint]
}

func NewDictionaryService(db *gorm.DB) *DictionaryService {
	return &DictionaryService{db: db}
}

// GetRandomWord 从数据库随机获取一个词
func (s *DictionaryService) GetRandomWord(ctx context.Context) (*models.Dictionary, error) {
	var word models.Dictionary
	if err := s.pickWord(ctx, &word); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 词典表为空时返回占位词条，避免前端和 E2E 因空库直接失败。
			return &models.Dictionary{
				Word:       "暂无词条",
				Trans:      datatypes.JSON([]byte(`["词典数据建设中"]`)),
				Sentences:  datatypes.JSON([]byte(`[]`)),
				Phrases:    datatypes.JSON([]byte(`[]`)),
				Synos:      datatypes.JSON([]byte(`[]`)),
				RelWords:   datatypes.JSON([]byte(`[]`)),
				Source:     "system",
				PhoneticUK: "",
				PhoneticUS: "",
			}, nil
		}
		return nil, apperr.Wrap(constant.DictionaryRandomWordFailed, err)
	}

	return &word, nil
}

func (s *DictionaryService) pickWord(ctx context.Context, word *models.Dictionary) error {
	// 仅缓存实际存在的主键，ID 有空洞时每个词仍有相同的抽中概率。
	ids, err := s.ids.get(ctx, constant.DictionaryIDsTTL, s.loadWordIDs)
	if err != nil {
		return err
	}
	db := s.db.WithContext(ctx)
	if len(ids) > 0 {
		err := db.Where("id = ?", ids[rand.IntN(len(ids))]).Take(word).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// 离线导入或删除了词条，本次按当前行号重选。
		s.ids.clear()
	}

	var count int64
	if err := db.Model(&models.Dictionary{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	return db.Offset(int(rand.Int64N(count))).First(word).Error
}

func (s *DictionaryService) loadWordIDs(ctx context.Context) ([]uint, error) {
	var ids []uint
	err := s.db.WithContext(ctx).Model(&models.Dictionary{}).
		Limit(constant.DictionaryMaxCachedIDs+1).Pluck("id", &ids).Error
	if len(ids) > constant.DictionaryMaxCachedIDs {
		// 超大词库按全表随机偏移读取，避免只抽到前一部分。
		return nil, err
	}
	return ids, err
}
