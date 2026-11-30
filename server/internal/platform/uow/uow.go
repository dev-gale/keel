// Package uow coordinates database transactions shared by application modules.
package uow

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var ErrNoTransaction = errors.New("uow: no transaction in context")

type transactionKey struct{}
type hooksKey struct{}

type Hook func()

type UnitOfWork struct{ db *gorm.DB }

func New(db *gorm.DB) *UnitOfWork { return &UnitOfWork{db: db} }

// NewUnitOfWork is an explicit alias for callers that prefer the full name.
func NewUnitOfWork(db *gorm.DB) *UnitOfWork { return New(db) }

func (u *UnitOfWork) Do(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := Tx(ctx); ok {
		return fn(ctx)
	}
	hooks := make([]Hook, 0, 2)
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(ctx, transactionKey{}, tx)
		txCtx = context.WithValue(txCtx, hooksKey{}, &hooks)
		return fn(txCtx)
	})
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		hook()
	}
	return nil
}

func Do(db *gorm.DB, ctx context.Context, fn func(context.Context) error) error {
	return New(db).Do(ctx, fn)
}

func Tx(ctx context.Context) (*gorm.DB, bool) {
	tx, ok := ctx.Value(transactionKey{}).(*gorm.DB)
	return tx, ok && tx != nil
}

func FromContext(ctx context.Context) (*gorm.DB, bool) { return Tx(ctx) }

func AfterCommit(ctx context.Context, hook Hook) {
	if hooks, ok := ctx.Value(hooksKey{}).(*[]Hook); ok && hooks != nil {
		*hooks = append(*hooks, hook)
	}
}
