package provider

// This file is the TMDB v3 API's wire vocabulary: the JSON shapes the client
// decodes, named after the provider's own fields so a mapping bug is a
// misspelled tag rather than a silent zero value. Only the fields this plugin
// reads are declared — TMDB answers with far more, and decoding into a shape
// that names them all would pin us to them.

// Genre is one TMDB genre.
type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Company is a production company on a film or series.
type Company struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logo_path"`
	OriginCountry string `json:"origin_country"`
}

// Network is a series' broadcaster.
type Network struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logo_path"`
	OriginCountry string `json:"origin_country"`
}

// Country is a production country.
type Country struct {
	ISO3166 string `json:"iso_3166_1"`
	Name    string `json:"name"`
}

// Collection is the franchise a film belongs to.
type Collection struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
	BackdropPath string `json:"backdrop_path"`
}

// ExternalIDs are the provider's cross-references. TVDBID is an int because
// TMDB sends a number (or 0), not a string.
type ExternalIDs struct {
	IMDbID string `json:"imdb_id"`
	TVDBID int    `json:"tvdb_id"`
}

// CastMember is one acting credit.
type CastMember struct {
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	Character          string `json:"character"`
	ProfilePath        string `json:"profile_path"`
	Order              int    `json:"order"`
	Gender             int    `json:"gender"`
	KnownForDepartment string `json:"known_for_department"`
}

// CrewMember is one crew credit. TMDB only gives job and department on the
// per-title credits; the aggregate form below carries them per role.
type CrewMember struct {
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	Job                string `json:"job"`
	Department         string `json:"department"`
	ProfilePath        string `json:"profile_path"`
	Gender             int    `json:"gender"`
	KnownForDepartment string `json:"known_for_department"`
}

// Credits is a title's cast and crew.
type Credits struct {
	Cast []CastMember `json:"cast"`
	Crew []CrewMember `json:"crew"`
}

// AggregateRole is one character an actor played across a series.
type AggregateRole struct {
	Character    string `json:"character"`
	EpisodeCount int    `json:"episode_count"`
}

// AggregateJob is one job a crew member held across a series.
type AggregateJob struct {
	Job          string `json:"job"`
	EpisodeCount int    `json:"episode_count"`
}

// AggregateCast is an actor's whole run on a series.
type AggregateCast struct {
	ID                int             `json:"id"`
	Name              string          `json:"name"`
	ProfilePath       string          `json:"profile_path"`
	Order             int             `json:"order"`
	Gender            int             `json:"gender"`
	Roles             []AggregateRole `json:"roles"`
	TotalEpisodeCount int             `json:"total_episode_count"`
}

// AggregateCrew is a crew member's whole run on a series.
type AggregateCrew struct {
	ID                int            `json:"id"`
	Name              string         `json:"name"`
	Department        string         `json:"department"`
	ProfilePath       string         `json:"profile_path"`
	Gender            int            `json:"gender"`
	Jobs              []AggregateJob `json:"jobs"`
	TotalEpisodeCount int            `json:"total_episode_count"`
}

// AggregateCredits is TMDB's one-row-per-person series credits.
type AggregateCredits struct {
	Cast []AggregateCast `json:"cast"`
	Crew []AggregateCrew `json:"crew"`
}

// Video is one trailer/teaser/featurette on an external site.
type Video struct {
	ID          string `json:"id"`
	ISO639      string `json:"iso_639_1"`
	ISO3166     string `json:"iso_3166_1"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Site        string `json:"site"`
	Size        int    `json:"size"`
	Type        string `json:"type"`
	Official    bool   `json:"official"`
	PublishedAt string `json:"published_at"`
}

// Videos is the videos sub-resource.
type Videos struct {
	Results []Video `json:"results"`
}

// Image is one artwork record: a path, its dimensions and its language tag.
type Image struct {
	FilePath    string  `json:"file_path"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	AspectRatio float64 `json:"aspect_ratio"`
	ISO639      string  `json:"iso_639_1"`
	VoteAverage float64 `json:"vote_average"`
	VoteCount   int     `json:"vote_count"`
}

// ImageSet is the images sub-resource. TMDB uses the same keys for a title and
// a season; a season simply answers posters and stills.
type ImageSet struct {
	Backdrops []Image `json:"backdrops"`
	Logos     []Image `json:"logos"`
	Posters   []Image `json:"posters"`
	Stills    []Image `json:"stills"`
	Profiles  []Image `json:"profiles"`
}

// ReleaseDate is one certification/release event in one country. Type 3 is
// theatrical, which is the certification a viewer recognises for a film.
type ReleaseDate struct {
	Certification string `json:"certification"`
	Type          int    `json:"type"`
	ReleaseDate   string `json:"release_date"`
}

// ReleaseDateCountry groups a country's release dates.
type ReleaseDateCountry struct {
	ISO3166      string        `json:"iso_3166_1"`
	ReleaseDates []ReleaseDate `json:"release_dates"`
}

// ReleaseDates is the release_dates sub-resource.
type ReleaseDates struct {
	Results []ReleaseDateCountry `json:"results"`
}

// ContentRating is one country's age rating for a series.
type ContentRating struct {
	ISO3166 string `json:"iso_3166_1"`
	Rating  string `json:"rating"`
}

// ContentRatings is the content_ratings sub-resource.
type ContentRatings struct {
	Results []ContentRating `json:"results"`
}

// SeasonSummary is a season as listed on the series itself.
type SeasonSummary struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	Overview     string  `json:"overview"`
	AirDate      string  `json:"air_date"`
	SeasonNumber int     `json:"season_number"`
	EpisodeCount int     `json:"episode_count"`
	PosterPath   string  `json:"poster_path"`
	VoteAverage  float64 `json:"vote_average"`
}

// Creator is a series creator. TMDB lists creators on the show, not in its
// credits, so this is the only place they appear.
type Creator struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
}

// MovieDetail is /movie/{id} with the appended sub-resources this plugin asks
// for.
type MovieDetail struct {
	ID                  int               `json:"id"`
	Title               string            `json:"title"`
	OriginalTitle       string            `json:"original_title"`
	Overview            string            `json:"overview"`
	Tagline             string            `json:"tagline"`
	ReleaseDate         string            `json:"release_date"`
	Runtime             int               `json:"runtime"`
	Status              string            `json:"status"`
	Popularity          float64           `json:"popularity"`
	VoteAverage         float64           `json:"vote_average"`
	VoteCount           int               `json:"vote_count"`
	IMDbID              string            `json:"imdb_id"`
	OriginalLanguage    string            `json:"original_language"`
	PosterPath          string            `json:"poster_path"`
	BackdropPath        string            `json:"backdrop_path"`
	Genres              []Genre           `json:"genres"`
	GenreIDs            []int             `json:"genre_ids"`
	ProductionCompanies []Company         `json:"production_companies"`
	ProductionCountries []Country         `json:"production_countries"`
	OriginCountry       []string          `json:"origin_country"`
	BelongsToCollection *Collection       `json:"belongs_to_collection"`
	Credits             *Credits          `json:"credits"`
	AggregateCredits    *AggregateCredits `json:"aggregate_credits"`
	Videos              *Videos           `json:"videos"`
	Images              *ImageSet         `json:"images"`
	ReleaseDates        *ReleaseDates     `json:"release_dates"`
	ExternalIDs         *ExternalIDs      `json:"external_ids"`
}

// TVDetail is /tv/{id} with the appended sub-resources this plugin asks for.
type TVDetail struct {
	ID                  int               `json:"id"`
	Name                string            `json:"name"`
	OriginalName        string            `json:"original_name"`
	Overview            string            `json:"overview"`
	Tagline             string            `json:"tagline"`
	FirstAirDate        string            `json:"first_air_date"`
	LastAirDate         string            `json:"last_air_date"`
	Status              string            `json:"status"`
	Type                string            `json:"type"`
	Popularity          float64           `json:"popularity"`
	VoteAverage         float64           `json:"vote_average"`
	VoteCount           int               `json:"vote_count"`
	OriginalLanguage    string            `json:"original_language"`
	PosterPath          string            `json:"poster_path"`
	BackdropPath        string            `json:"backdrop_path"`
	Genres              []Genre           `json:"genres"`
	GenreIDs            []int             `json:"genre_ids"`
	Networks            []Network         `json:"networks"`
	ProductionCompanies []Company         `json:"production_companies"`
	ProductionCountries []Country         `json:"production_countries"`
	OriginCountry       []string          `json:"origin_country"`
	NumberOfSeasons     int               `json:"number_of_seasons"`
	NumberOfEpisodes    int               `json:"number_of_episodes"`
	Seasons             []SeasonSummary   `json:"seasons"`
	CreatedBy           []Creator         `json:"created_by"`
	Credits             *Credits          `json:"credits"`
	AggregateCredits    *AggregateCredits `json:"aggregate_credits"`
	Videos              *Videos           `json:"videos"`
	Images              *ImageSet         `json:"images"`
	ContentRatings      *ContentRatings   `json:"content_ratings"`
	ExternalIDs         *ExternalIDs      `json:"external_ids"`
}

// Episode is one episode inside a season response.
type Episode struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Overview      string  `json:"overview"`
	AirDate       string  `json:"air_date"`
	EpisodeNumber int     `json:"episode_number"`
	SeasonNumber  int     `json:"season_number"`
	Runtime       int     `json:"runtime"`
	StillPath     string  `json:"still_path"`
	VoteAverage   float64 `json:"vote_average"`
	VoteCount     int     `json:"vote_count"`
}

// SeasonDetail is /tv/{id}/season/{n}: the season and every episode in it.
type SeasonDetail struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Overview     string    `json:"overview"`
	AirDate      string    `json:"air_date"`
	SeasonNumber int       `json:"season_number"`
	PosterPath   string    `json:"poster_path"`
	Episodes     []Episode `json:"episodes"`
}

// Person is /person/{id}.
type Person struct {
	ID                 int          `json:"id"`
	Name               string       `json:"name"`
	Biography          string       `json:"biography"`
	Birthday           string       `json:"birthday"`
	Deathday           string       `json:"deathday"`
	PlaceOfBirth       string       `json:"place_of_birth"`
	Homepage           string       `json:"homepage"`
	ProfilePath        string       `json:"profile_path"`
	Gender             int          `json:"gender"`
	KnownForDepartment string       `json:"known_for_department"`
	ExternalIDs        *ExternalIDs `json:"external_ids"`
}

// MovieResult is a film in a search, list or collection response.
type MovieResult struct {
	ID               int     `json:"id"`
	Title            string  `json:"title"`
	OriginalTitle    string  `json:"original_title"`
	OriginalLanguage string  `json:"original_language"`
	ReleaseDate      string  `json:"release_date"`
	Overview         string  `json:"overview"`
	Popularity       float64 `json:"popularity"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	GenreIDs         []int   `json:"genre_ids"`
}

// TVResult is a series in a search, list or collection response.
type TVResult struct {
	ID               int      `json:"id"`
	Name             string   `json:"name"`
	OriginalName     string   `json:"original_name"`
	OriginalLanguage string   `json:"original_language"`
	FirstAirDate     string   `json:"first_air_date"`
	Overview         string   `json:"overview"`
	Popularity       float64  `json:"popularity"`
	VoteAverage      float64  `json:"vote_average"`
	VoteCount        int      `json:"vote_count"`
	PosterPath       string   `json:"poster_path"`
	BackdropPath     string   `json:"backdrop_path"`
	GenreIDs         []int    `json:"genre_ids"`
	OriginCountry    []string `json:"origin_country"`
}

// MultiResult is one /search/multi or /trending result, which may be a film, a
// series or a person. MediaType decides which fields are populated.
type MultiResult struct {
	ID               int     `json:"id"`
	MediaType        string  `json:"media_type"`
	Title            string  `json:"title"`
	Name             string  `json:"name"`
	OriginalTitle    string  `json:"original_title"`
	OriginalName     string  `json:"original_name"`
	OriginalLanguage string  `json:"original_language"`
	ReleaseDate      string  `json:"release_date"`
	FirstAirDate     string  `json:"first_air_date"`
	Overview         string  `json:"overview"`
	Popularity       float64 `json:"popularity"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	GenreIDs         []int   `json:"genre_ids"`
}

// Page is a paginated TMDB answer. The concrete result set is decoded by the
// caller because movies, series and multi answers have different shapes.
type Page[T any] struct {
	Page         int `json:"page"`
	TotalPages   int `json:"total_pages"`
	TotalResults int `json:"total_results"`
	Results      []T `json:"results"`
}

// PersonResult is a person in a /find answer.
type PersonResult struct {
	ID int `json:"id"`
}

// FindResult is /find/{id}: the same external id resolved per media type.
type FindResult struct {
	MovieResults  []MovieResult  `json:"movie_results"`
	TVResults     []TVResult     `json:"tv_results"`
	PersonResults []PersonResult `json:"person_results"`
}

// CollectionResult is /collection/{id}: a franchise and its films.
type CollectionResult struct {
	ID           int           `json:"id"`
	Name         string        `json:"name"`
	Overview     string        `json:"overview"`
	PosterPath   string        `json:"poster_path"`
	BackdropPath string        `json:"backdrop_path"`
	Parts        []MovieResult `json:"parts"`
}

// WatchProvider is one streaming/rental service in one region.
type WatchProvider struct {
	ProviderID      int    `json:"provider_id"`
	ProviderName    string `json:"provider_name"`
	LogoPath        string `json:"logo_path"`
	DisplayPriority int    `json:"display_priority"`
}

// RegionProviders is one region's availability. Any list may be absent; an
// empty list and a missing key mean the same thing.
type RegionProviders struct {
	Link     string          `json:"link"`
	Flatrate []WatchProvider `json:"flatrate"`
	Rent     []WatchProvider `json:"rent"`
	Buy      []WatchProvider `json:"buy"`
	Free     []WatchProvider `json:"free"`
	Ads      []WatchProvider `json:"ads"`
}

// WatchProviders is /movie|tv/{id}/watch/providers, keyed by ISO region.
type WatchProviders struct {
	ID      int                        `json:"id"`
	Results map[string]RegionProviders `json:"results"`
}

// GenreList is /genre/{movie,tv}/list.
type GenreList struct {
	Genres []Genre `json:"genres"`
}

// Configuration is /configuration, used to prove the key works.
type Configuration struct {
	Images struct {
		SecureBaseURL string `json:"secure_base_url"`
	} `json:"images"`
}
