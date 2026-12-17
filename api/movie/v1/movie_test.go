package moviev1

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

func TestGeneratedMessages(t *testing.T) {
	movie := &Movie{Id: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky"}
	if movie.GetId() != 1 || movie.GetTitle() != "Solaris" || movie.GetYear() != 1972 || movie.GetDirector() != "Andrei Tarkovsky" {
		t.Fatalf("unexpected getters: %+v", movie)
	}
	if movie.String() == "" || movie.ProtoReflect() == nil {
		t.Fatalf("unexpected generated methods: %+v", movie)
	}
	if _, path := movie.Descriptor(); len(path) == 0 {
		t.Fatal("descriptor returned empty path")
	}
	var nilMovie *Movie
	if nilMovie.GetId() != 0 || nilMovie.GetTitle() != "" || nilMovie.GetYear() != 0 || nilMovie.GetDirector() != "" {
		t.Fatal("nil movie getters must return zero values")
	}
	if _, path := nilMovie.Descriptor(); len(path) == 0 {
		t.Fatal("nil descriptor returned empty path")
	}
	movie.Reset()

	request := &LoadMoviesRequest{From: 1, To: 3}
	if request.GetFrom() != 1 || request.GetTo() != 3 || request.String() == "" || request.ProtoReflect() == nil {
		t.Fatalf("unexpected LoadMoviesRequest: %+v", request)
	}
	if _, path := request.Descriptor(); len(path) == 0 {
		t.Fatal("request descriptor returned empty path")
	}
	var nilRequest *LoadMoviesRequest
	if nilRequest.GetFrom() != 0 || nilRequest.GetTo() != 0 {
		t.Fatal("nil request getters must return zero values")
	}
	request.Reset()

	response := &LoadMoviesResponse{
		Movies: []*Movie{{Id: 1, Title: "Solaris"}},
		Errors: []*MovieError{{Id: 2, Message: "failed"}},
	}
	if len(response.GetMovies()) != 1 || len(response.GetErrors()) != 1 || response.String() == "" ||
		response.ProtoReflect() == nil {
		t.Fatalf("unexpected LoadMoviesResponse: %+v", response)
	}
	if _, path := response.Descriptor(); len(path) == 0 {
		t.Fatal("response descriptor returned empty path")
	}
	var nilResponse *LoadMoviesResponse
	if nilResponse.GetMovies() != nil || nilResponse.GetErrors() != nil {
		t.Fatal("nil response getters must return nil")
	}
	response.Reset()

	movieError := &MovieError{Id: 2, Message: "failed"}
	if movieError.GetId() != 2 || movieError.GetMessage() != "failed" || movieError.String() == "" ||
		movieError.ProtoReflect() == nil {
		t.Fatalf("unexpected MovieError: %+v", movieError)
	}
	if _, path := movieError.Descriptor(); len(path) == 0 {
		t.Fatal("error descriptor returned empty path")
	}
	var nilError *MovieError
	if nilError.GetId() != 0 || nilError.GetMessage() != "" {
		t.Fatal("nil movie error getters must return zero values")
	}
	movieError.Reset()

	lastRequest := &GetLastMovieRequest{}
	_ = lastRequest.String()
	if lastRequest.ProtoReflect() == nil {
		t.Fatalf("unexpected GetLastMovieRequest: %+v", lastRequest)
	}
	if _, path := lastRequest.Descriptor(); len(path) == 0 {
		t.Fatal("last request descriptor returned empty path")
	}
	lastRequest.Reset()

	original := &LoadMoviesResponse{
		Movies: []*Movie{{Id: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky"}},
		Errors: []*MovieError{{Id: 2, Message: "failed"}},
	}
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded LoadMoviesResponse
	if err := proto.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.GetMovies()) != 1 || decoded.GetMovies()[0].GetTitle() != "Solaris" {
		t.Fatalf("unexpected decoded response: %+v", &decoded)
	}
}

func TestUnimplementedServer(t *testing.T) {
	server := &UnimplementedMovieServiceServer{}
	if _, err := server.LoadMovies(context.Background(), &LoadMoviesRequest{}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("expected Unimplemented, got %v", err)
	}
	if _, err := server.GetLastMovie(context.Background(), &GetLastMovieRequest{}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("expected Unimplemented, got %v", err)
	}
	server.mustEmbedUnimplementedMovieServiceServer()
	server.testEmbeddedByValue()
}

type testMovieServiceServer struct {
	UnimplementedMovieServiceServer
}

func (testMovieServiceServer) LoadMovies(context.Context, *LoadMoviesRequest) (*LoadMoviesResponse, error) {
	return &LoadMoviesResponse{Movies: []*Movie{{Id: 1, Title: "Solaris"}}}, nil
}

func (testMovieServiceServer) GetLastMovie(context.Context, *GetLastMovieRequest) (*Movie, error) {
	return &Movie{Id: 3, Title: "Last"}, nil
}

func TestGeneratedGRPCService(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	RegisterMovieServiceServer(server, testMovieServiceServer{})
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

	client := NewMovieServiceClient(conn)
	response, err := client.LoadMovies(context.Background(), &LoadMoviesRequest{From: 1, To: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.GetMovies()) != 1 || response.GetMovies()[0].GetTitle() != "Solaris" {
		t.Fatalf("unexpected response: %+v", response)
	}
	movie, err := client.GetLastMovie(context.Background(), &GetLastMovieRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if movie.GetId() != 3 || movie.GetTitle() != "Last" {
		t.Fatalf("unexpected movie: %+v", movie)
	}
}
