package grpcapi

import (
	"context"
	"errors"
	"net"
	"testing"

	moviev1 "github.com/khusainovilas/go-spbu-practice/api/movie/v1"
	"github.com/khusainovilas/go-spbu-practice/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type fakeService struct {
	loadMovies func(context.Context, int, int) (domain.LoadResult, error)
	getLast    func(context.Context) (domain.Movie, error)
	search     func(context.Context, string) ([]domain.Movie, error)
}

func (f *fakeService) LoadMovies(ctx context.Context, from, to int) (domain.LoadResult, error) {
	return f.loadMovies(ctx, from, to)
}

func (f *fakeService) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	return f.getLast(ctx)
}

func (f *fakeService) Search(ctx context.Context, query string) ([]domain.Movie, error) {
	if f.search == nil {
		return nil, nil
	}
	return f.search(ctx, query)
}

func TestLoadMoviesGRPC(t *testing.T) {
	t.Run("success and partial errors", func(t *testing.T) {
		service := &fakeService{loadMovies: func(_ context.Context, from, to int) (domain.LoadResult, error) {
			if from != 1 || to != 3 {
				t.Fatalf("unexpected range %d..%d", from, to)
			}
			return domain.LoadResult{
				Movies: []domain.Movie{{ID: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky"}},
				Failed: []domain.FailedMovie{{ID: 3, Err: domain.ErrNotFound}},
			}, nil
		}}
		resp, err := New(service).LoadMovies(context.Background(), &moviev1.LoadMoviesRequest{From: 1, To: 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.GetMovies()) != 1 || resp.GetMovies()[0].GetId() != 1 ||
			resp.GetMovies()[0].GetTitle() != "Solaris" ||
			resp.GetMovies()[0].GetYear() != 1972 ||
			resp.GetMovies()[0].GetDirector() != "Andrei Tarkovsky" {
			t.Fatalf("unexpected movies: %+v", resp.GetMovies())
		}
		if len(resp.GetErrors()) != 1 || resp.GetErrors()[0].GetId() != 3 || resp.GetErrors()[0].GetMessage() == "" {
			t.Fatalf("unexpected errors: %+v", resp.GetErrors())
		}
	})

	t.Run("all not found", func(t *testing.T) {
		service := &fakeService{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
			return domain.LoadResult{Failed: []domain.FailedMovie{{ID: 1, Err: domain.ErrNotFound}}}, nil
		}}
		_, err := New(service).LoadMovies(context.Background(), &moviev1.LoadMoviesRequest{From: 1, To: 1})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("expected NotFound, got %v", err)
		}
	})

	t.Run("all failed upstream", func(t *testing.T) {
		service := &fakeService{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
			return domain.LoadResult{Failed: []domain.FailedMovie{{ID: 1, Err: domain.ErrUpstream}}}, nil
		}}
		_, err := New(service).LoadMovies(context.Background(), &moviev1.LoadMoviesRequest{From: 1, To: 1})
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("expected Unavailable, got %v", err)
		}
	})

	errorCases := []struct {
		err  error
		code codes.Code
	}{
		{domain.ErrInvalidRange, codes.InvalidArgument},
		{context.Canceled, codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{domain.ErrNotFound, codes.NotFound},
		{domain.ErrUpstream, codes.Unavailable},
		{errors.New("other"), codes.Internal},
	}
	for _, tt := range errorCases {
		t.Run("service error "+tt.err.Error(), func(t *testing.T) {
			service := &fakeService{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
				return domain.LoadResult{}, tt.err
			}}
			_, err := New(service).LoadMovies(context.Background(), &moviev1.LoadMoviesRequest{From: 1, To: 1})
			if status.Code(err) != tt.code {
				t.Fatalf("expected %s, got %v", tt.code, err)
			}
		})
	}
}

func TestGetLastMovieGRPC(t *testing.T) {
	service := &fakeService{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{ID: 3, Title: "Last", Year: 2014, Director: "Wes Anderson"}, nil
	}}
	item, err := New(service).GetLastMovie(context.Background(), &moviev1.GetLastMovieRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if item.GetId() != 3 || item.GetTitle() != "Last" || item.GetYear() != 2014 || item.GetDirector() != "Wes Anderson" {
		t.Fatalf("unexpected movie: %+v", item)
	}

	service = &fakeService{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{}, domain.ErrNotFound
	}}
	_, err = New(service).GetLastMovie(context.Background(), &moviev1.GetLastMovieRequest{})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

func TestGeneratedGRPCClientServer(t *testing.T) {
	service := &fakeService{
		loadMovies: func(_ context.Context, from, to int) (domain.LoadResult, error) {
			return domain.LoadResult{Movies: []domain.Movie{{ID: from, Title: "Movie", Year: 2000}}}, nil
		},
		getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 3, Title: "Last"}, nil
		},
	}

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	moviev1.RegisterMovieServiceServer(server, New(service))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := moviev1.NewMovieServiceClient(conn)
	resp, err := client.LoadMovies(context.Background(), &moviev1.LoadMoviesRequest{From: 1, To: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetMovies()) != 1 || resp.GetMovies()[0].GetId() != 1 {
		t.Fatalf("unexpected LoadMovies response: %+v", resp)
	}
	last, err := client.GetLastMovie(context.Background(), &moviev1.GetLastMovieRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if last.GetId() != 3 || last.GetTitle() != "Last" {
		t.Fatalf("unexpected GetLastMovie response: %+v", last)
	}
}
