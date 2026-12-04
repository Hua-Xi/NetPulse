// Portable field allowlist matching NetPulse 1.0.0 projectio.Package.
package site

type Port struct {
	Number          int
	Protocol, State string
}

type Device struct {
	Model                              string `json:"model,omitempty"`
	Serial                             string `json:"serial,omitempty"`
	LinkPort                           string `json:"linkPort,omitempty"`
	LinkIPv6                           string `json:"linkIPv6,omitempty"`
	Source                             string `json:"source,omitempty"`
	IP, MAC, Name, Kind, Vendor, State string
	Ports                              []Port
}

type Asset struct {
	NetworkKey             string `json:"networkKey,omitempty"`
	Device                 Device
	Name, Area, Tags, Seen string
	Trusted                bool
	Baseline               *Device
}

type Scan struct {
	Adapter                 string `json:"adapter,omitempty"`
	LocalIP                 string `json:"localIP,omitempty"`
	Complete                bool   `json:"complete,omitempty"`
	NetworkKey              string `json:"networkKey,omitempty"`
	ID, Time, Source, Scope string
	Devices                 []Device
}

type Summary struct {
	ID, Kind, Target, State, StartedAt, FinishedAt string
	Stats                                          Stats
}

type Reservation struct {
	IP       string `json:"ip"`
	Note     string `json:"note"`
	Reserved bool   `json:"reserved"`
}

type Package struct {
	Books        []Book           `json:"playbooks,omitempty"`
	Schema       string           `json:"schema"`
	Project      Project          `json:"project"`
	Assets       []Asset          `json:"assets"`
	Scans        []Scan           `json:"snapshots"`
	Graph        Graph            `json:"graph"`
	Map          Map              `json:"map"`
	Health       Snapshot         `json:"health"`
	Targets      []TargetBookmark `json:"targets"`
	History      []Summary        `json:"history"`
	Workspaces   []Workspace      `json:"workspaces"`
	Reservations []Reservation    `json:"reservations"`
}

type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SiteNote  string `json:"siteNote"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Book struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}

type Node struct {
	NetworkKey string `json:"networkKey,omitempty"`
	External   bool   `json:"external,omitempty"`
	Peer       string `json:"peer,omitempty"`
	ID         string `json:"id"`
	Label      string `json:"label"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	Parent     string `json:"parent"`
	Evidence   string `json:"evidence"`
	Fog        bool   `json:"fog"`
	Manual     bool   `json:"manual"`
}

type Graph struct {
	ClearedAt map[string]string `json:"clearedAt,omitempty"`
	HintIDs   []string          `json:"hintIDs,omitempty"`
	Cursor    int64             `json:"cursor"`
	Nodes     map[string]Node   `json:"nodes"`
	Hints     []string          `json:"hints"`
}

type Pin struct {
	IP    string  `json:"ip"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type Map struct {
	CAD   *Drawing `json:"cad,omitempty"`
	Photo string   `json:"photo"`
	Pins  []Pin    `json:"pins"`
}

type Vertex struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Bulge float64 `json:"bulge,omitempty"`
}

type Shape struct {
	Kind   string   `json:"kind"`
	Layer  string   `json:"layer"`
	Points []Vertex `json:"points"`
	Closed bool     `json:"closed,omitempty"`
	Radius float64  `json:"radius,omitempty"`
	Start  float64  `json:"start,omitempty"`
	End    float64  `json:"end,omitempty"`
	Height float64  `json:"height,omitempty"`
	Text   string   `json:"text,omitempty"`
}

type Drawing struct {
	Shapes []Shape  `json:"shapes"`
	Hidden []string `json:"hidden"`
}

type TargetBookmark struct {
	Target string `json:"target"`
	Note   string `json:"note"`
}

type Snapshot struct {
	Time    string            `json:"time"`
	Facts   map[string]string `json:"facts"`
	Latency []Reading         `json:"latency"`
	Scan    string            `json:"scan"`
}

type Reading struct {
	IP     string  `json:"ip"`
	Status string  `json:"status"`
	MS     float64 `json:"ms"`
}

type Target struct {
	IP       string `json:"ip"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	Role     string `json:"role"`
}

type Workspace struct {
	Name       string   `json:"name"`
	Targets    []Target `json:"targets"`
	Payload    int      `json:"payload"`
	Burst      int      `json:"burst"`
	Camera     bool     `json:"camera"`
	Privacy    bool     `json:"privacy"`
	Evidence   bool     `json:"evidence"`
	Toast      bool     `json:"toast"`
	Sound      bool     `json:"sound"`
	SpikeMS    int      `json:"spikeMs"`
	LossRounds int      `json:"lossRounds"`
}

type Stats struct {
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	Lost     int     `json:"lost"`
	LossPct  float64 `json:"lossPercent"`
	MinMs    float64 `json:"minMs"`
	MaxMs    float64 `json:"maxMs"`
	AvgMs    float64 `json:"avgMs"`
	JitterMs float64 `json:"jitterMs"`
	P95Ms    float64 `json:"p95Ms"`
}
