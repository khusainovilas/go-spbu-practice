package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

func ptr[T any](value T) *T {
	return &value
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()

	admin, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}

	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("create schema: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		admin.Close()
		t.Fatalf("parse config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		admin.Close()
		t.Fatalf("create schema pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	return pool
}

func TestOpenErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Open(ctx, "://bad"); err == nil {
		t.Fatal("expected invalid DSN error")
	}
	if _, err := Open(ctx, "postgres://course:course@127.0.0.1:1/movies?sslmode=disable&connect_timeout=1"); err == nil {
		t.Fatal("expected ping error")
	}
}

func TestApplyMigrationsPreservesMoviesAndAddsNullableColumns(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	migration001, err := migrationFiles.ReadFile("migrations/001_create_movies.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(migration001)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO movies (id, title, year, director) VALUES (1, 'Solaris', 1972, 'Andrei Tarkovsky')`,
	); err != nil {
		t.Fatal(err)
	}

	if err := ApplyMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(pool)
	movie, err := repo.GetLast(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if movie.ID != 1 || movie.Title != "Solaris" || movie.Genre != nil || movie.DurationMinutes != nil ||
		movie.WikidataID != nil || movie.PosterImageURL != nil || movie.Ratings != nil {
		t.Fatalf("unexpected migrated movie: %+v", movie)
	}

	var nullable int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = 'movies'
		  AND column_name IN ('genre', 'duration_minutes', 'wikidata_id', 'poster_image_url', 'ratings')
		  AND is_nullable = 'YES'
	`).Scan(&nullable); err != nil {
		t.Fatal(err)
	}
	if nullable != 5 {
		t.Fatalf("expected 5 nullable columns, got %d", nullable)
	}
}

func TestRepositoryQueriesAndUpsert(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if err := ApplyMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)

	if _, err := repo.GetLast(ctx); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found on empty table, got %v", err)
	}

	solaris := domain.Movie{
		ID:              1,
		Title:           "Solaris",
		Year:            1972,
		Director:        "Andrei Tarkovsky",
		Genre:           ptr("Sci-Fi"),
		DurationMinutes: ptr(167),
		WikidataID:      ptr("Q29658"),
		PosterImageURL:  ptr("https://example.com/solaris.jpg"),
		Ratings:         ptr(8.4),
	}
	if err := repo.Upsert(ctx, solaris); err != nil {
		t.Fatal(err)
	}
	if err := repo.Upsert(ctx, domain.Movie{ID: 2, Title: "Spirited Away", Year: 2001, Director: "Hayao Miyazaki"}); err != nil {
		t.Fatal(err)
	}

	missingDetails, err := repo.ListIDsMissingDetails(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(missingDetails) != 1 || missingDetails[0] != 2 {
		t.Fatalf("unexpected ids missing details: %v", missingDetails)
	}

	last, err := repo.GetLast(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if last.ID != 2 || last.Title != "Spirited Away" || last.Genre != nil || last.Ratings != nil {
		t.Fatalf("unexpected last movie: %+v", last)
	}

	rangeMovies, err := repo.ListRange(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rangeMovies) != 2 || rangeMovies[0].ID != 1 || rangeMovies[1].ID != 2 {
		t.Fatalf("unexpected range movies: %+v", rangeMovies)
	}
	if rangeMovies[0].Genre == nil || *rangeMovies[0].Genre != "Sci-Fi" ||
		rangeMovies[0].DurationMinutes == nil || *rangeMovies[0].DurationMinutes != 167 ||
		rangeMovies[0].WikidataID == nil || *rangeMovies[0].WikidataID != "Q29658" ||
		rangeMovies[0].PosterImageURL == nil || *rangeMovies[0].PosterImageURL != "https://example.com/solaris.jpg" ||
		rangeMovies[0].Ratings == nil || *rangeMovies[0].Ratings != 8.4 {
		t.Fatalf("details were not saved: %+v", rangeMovies[0])
	}

	byIDs, err := repo.ListByIDs(ctx, []int{2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(byIDs) != 2 || byIDs[0].ID != 1 || byIDs[1].ID != 2 {
		t.Fatalf("unexpected movies by ids: %+v", byIDs)
	}
	empty, err := repo.ListByIDs(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("unexpected empty result: %+v, %v", empty, err)
	}

	ids, err := repo.ListIDs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("unexpected ids: %v", ids)
	}

	if err := repo.Upsert(ctx, domain.Movie{ID: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky"}); err != nil {
		t.Fatal(err)
	}
	updates, err := repo.ListByIDs(ctx, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || updates[0].Genre != nil || updates[0].Ratings != nil {
		t.Fatalf("upsert did not update existing movie: %+v", updates)
	}
	count, err := repo.ListIDs(ctx)
	if err != nil || len(count) != 2 {
		t.Fatalf("upsert created duplicate: ids=%v err=%v", count, err)
	}
}

func TestRepositoryAndMigrationErrors(t *testing.T) {
	pool := testPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := ApplyMigrations(ctx, pool); err == nil {
		t.Fatal("expected migration error with canceled context")
	}
	repo := NewRepository(pool)
	if _, err := repo.GetLast(ctx); err == nil {
		t.Fatal("expected GetLast error")
	}
	if _, err := repo.ListRange(ctx, 1, 2); err == nil {
		t.Fatal("expected ListRange error")
	}
	if _, err := repo.ListByIDs(ctx, []int{1}); err == nil {
		t.Fatal("expected ListByIDs error")
	}
	if _, err := repo.ListIDs(ctx); err == nil {
		t.Fatal("expected ListIDs error")
	}
	if _, err := repo.ListIDsMissingDetails(ctx); err == nil {
		t.Fatal("expected ListIDsMissingDetails error")
	}
	if err := repo.Upsert(ctx, domain.Movie{ID: 1}); err == nil {
		t.Fatal("expected Upsert error")
	}
}
