package gormstore

import (
	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"time"

	"gorm.io/gorm"
)

// AdminLoginStore GORM 管理员登录日志存储。
type AdminLoginStore struct {
	db *gorm.DB
}

func NewAdminLoginStore(db *gorm.DB) *AdminLoginStore {
	return &AdminLoginStore{db: db}
}

// Create 写入一条日志
func (r *AdminLoginStore) Create(log *domain.AdminLoginLog) error {
	if log == nil {
		return nil
	}
	return r.db.Create(log).Error
}

// List 分页查询
func (r *AdminLoginStore) List(filter contract.AdminLoginFilter) ([]domain.AdminLoginLog, int64, error) {
	query := r.db.Model(&domain.AdminLoginLog{})
	if filter.AdminID != nil {
		query = query.Where("admin_id = ?", *filter.AdminID)
	}
	if filter.Username != "" {
		query = query.Where("username = ?", filter.Username)
	}
	if filter.EventType != "" {
		query = query.Where("event_type = ?", filter.EventType)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query = gormutil.ApplyPagination(query, filter.Page, filter.PageSize)

	logs := make([]domain.AdminLoginLog, 0)
	if err := query.Order("id desc").Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

var _ contract.AdminLoginRepository = (*AdminLoginStore)(nil)

type UpstreamRequestStore struct{ db *gorm.DB }

func NewUpstreamRequestStore(db *gorm.DB) *UpstreamRequestStore { return &UpstreamRequestStore{db: db} }

func (s *UpstreamRequestStore) Record(item domain.UpstreamRequestLog) error {
	if err := s.CleanupExpired(); err != nil {
		return err
	}
	return s.db.Create(&item).Error
}

func (s *UpstreamRequestStore) List(filter contract.UpstreamRequestFilter) ([]domain.UpstreamRequestLog, int64, error) {
	if err := s.CleanupExpired(); err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&domain.UpstreamRequestLog{}).Where("created_at >= ?", time.Now().Add(-7*24*time.Hour))
	if filter.ConnectionID > 0 {
		query = query.Where("connection_id = ?", filter.ConnectionID)
	}
	if filter.Status > 0 {
		query = query.Where("status_code = ?", filter.Status)
	}
	if filter.RequestID != "" {
		query = query.Where("request_id = ?", filter.RequestID)
	}
	if filter.From != nil {
		query = query.Where("created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("created_at <= ?", *filter.To)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := filter.Page, filter.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	var items []domain.UpstreamRequestLog
	err := query.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error
	return items, total, err
}

func (s *UpstreamRequestStore) CleanupExpired() error {
	return s.db.Where("created_at < ?", time.Now().Add(-7*24*time.Hour)).Delete(&domain.UpstreamRequestLog{}).Error
}
