package app_test

import (
	"context"
	"testing"

	"github.com/atlas-commerce/api/internal/modules/catalog/app"
	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	products  []domain.Product
	lastQuery domain.ListQuery
	created   int
	archived  int
	updated   int
}

func (f *fakeRepo) List(_ context.Context, q domain.ListQuery) ([]domain.Product, int, error) {
	f.lastQuery = q
	return f.products, len(f.products), nil
}
func (f *fakeRepo) BySlug(_ context.Context, slug string) (domain.Product, error) {
	for _, p := range f.products {
		if p.Slug == slug {
			return p, nil
		}
	}
	return domain.Product{}, domain.ErrProductNotFound
}
func (f *fakeRepo) Create(_ context.Context, _ domain.Product, _ []domain.Variant) error {
	f.created++
	return nil
}
func (f *fakeRepo) Archive(context.Context, uuid.UUID) error {
	f.archived++
	return nil
}
func (f *fakeRepo) Update(context.Context, domain.ProductUpdate) error {
	f.updated++
	return nil
}

type fakeSearch struct{ ids []uuid.UUID }

func (f fakeSearch) Index(context.Context, []domain.SearchDoc) error { return nil }
func (f fakeSearch) Search(context.Context, string, string, int) ([]uuid.UUID, error) {
	return f.ids, nil
}

func TestList_UsesSearchIDsWhenTextPresent(t *testing.T) {
	wantID := uuid.New()
	repo := &fakeRepo{products: []domain.Product{{ID: wantID, Slug: "x", Title: "X"}}}
	svc := app.NewService(repo, fakeSearch{ids: []uuid.UUID{wantID}}, events.NewBus())

	res, err := svc.List(context.Background(), domain.ListQuery{Text: "shoe"})
	require.NoError(t, err)
	require.Equal(t, 1, res.Total)
	// search resolved IDs and the text filter was cleared before hitting the repo
	require.Equal(t, []uuid.UUID{wantID}, repo.lastQuery.IDs)
	require.Empty(t, repo.lastQuery.Text)
	require.Equal(t, 24, repo.lastQuery.PerPage) // normalized default
}

func TestCreateProduct_RejectsDuplicateSlug(t *testing.T) {
	repo := &fakeRepo{products: []domain.Product{{Slug: "taken"}}}
	svc := app.NewService(repo, fakeSearch{}, events.NewBus())

	_, err := svc.CreateProduct(context.Background(), app.CreateProductInput{Title: "T", Slug: "taken"})
	require.ErrorIs(t, err, domain.ErrSlugTaken)
	require.Equal(t, 0, repo.created)
}

func TestCreateProduct_Succeeds(t *testing.T) {
	repo := &fakeRepo{}
	svc := app.NewService(repo, fakeSearch{}, events.NewBus())

	id, err := svc.CreateProduct(context.Background(), app.CreateProductInput{
		Title: "Tee", Slug: "tee",
		Variants: []domain.Variant{{Title: "M", SKUs: []domain.SKU{{Code: "TEE-M", Price: domain.Money{Amount: 1999, Currency: "USD"}}}}},
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	require.Equal(t, 1, repo.created)
}

func TestArchiveProduct_Succeeds(t *testing.T) {
	repo := &fakeRepo{}
	svc := app.NewService(repo, fakeSearch{}, events.NewBus())

	require.NoError(t, svc.ArchiveProduct(context.Background(), uuid.New(), nil))
	require.Equal(t, 1, repo.archived)
}

func TestUpdateProduct_Succeeds(t *testing.T) {
	repo := &fakeRepo{}
	svc := app.NewService(repo, fakeSearch{}, events.NewBus())
	require.NoError(t, svc.UpdateProduct(context.Background(), domain.ProductUpdate{
		ID: uuid.New(), Title: "Updated tee", Slug: "updated-tee",
	}))
	require.Equal(t, 1, repo.updated)
}
