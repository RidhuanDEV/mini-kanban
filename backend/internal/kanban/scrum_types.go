package kanban

import "time"

type Epic struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"projectId"`
	Code          string    `json:"code"`
	Title         string    `json:"title"`
	DescriptionMd string    `json:"descriptionMd"`
	Status        string    `json:"status"`
	Priority      string    `json:"priority"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Sprint struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"projectId"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	GoalMd         string    `json:"goalMd"`
	Status         string    `json:"status"`
	StartDate      string    `json:"startDate"`
	EndDate        string    `json:"endDate"`
	CapacityPoints int       `json:"capacityPoints"`
	RetroSummaryMd string    `json:"retroSummaryMd"`
	RetroActions   []string  `json:"retroActions"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type ERDColumn struct {
	Name       string `json:"name"`
	DataType   string `json:"dataType"`
	PrimaryKey bool   `json:"primaryKey"`
	ForeignKey string `json:"foreignKey"`
	Nullable   bool   `json:"nullable"`
	Unique     bool   `json:"unique"`
	DefaultVal string `json:"defaultVal"`
}

type ERDIndex struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
	Where   string   `json:"where"`
}

type ERDRelation struct {
	TargetEntity string `json:"targetEntity"`
	Cardinality  string `json:"cardinality"`
	Label        string `json:"label"`
}

type ERDEntity struct {
	ID            string        `json:"id"`
	ProjectID     string        `json:"projectId"`
	Code          string        `json:"code"`
	TableName     string        `json:"tableName"`
	DescriptionMd string        `json:"descriptionMd"`
	RLSEnabled    bool          `json:"rlsEnabled"`
	Columns       []ERDColumn   `json:"columns"`
	Indexes       []ERDIndex    `json:"indexes"`
	Relations     []ERDRelation `json:"relations"`
	PosX          int           `json:"posX"`
	PosY          int           `json:"posY"`
	Version       int           `json:"version"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type APIContract struct {
	ID               string    `json:"id"`
	ProjectID        string    `json:"projectId"`
	Code             string    `json:"code"`
	Method           string    `json:"method"`
	Path             string    `json:"path"`
	Summary          string    `json:"summary"`
	AuthPolicy       string    `json:"authPolicy"`
	RequestSchemaMd  string    `json:"requestSchemaMd"`
	ResponseSchemaMd string    `json:"responseSchemaMd"`
	ErrorCodes       []int     `json:"errorCodes"`
	FrCodes          []string  `json:"frCodes"`
	ErdCodes         []string  `json:"erdCodes"`
	Version          int       `json:"version"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type ChecklistItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Done  bool   `json:"done"`
}

type BurndownPoint struct {
	Day       int `json:"day"`
	Ideal     int `json:"ideal"`
	Remaining int `json:"remaining"`
}

type SprintVelocityPoint struct {
	SprintCode string `json:"sprintCode"`
	Committed  int    `json:"committed"`
	Completed  int    `json:"completed"`
}

type SprintMetrics struct {
	ActiveSprintCode     string                `json:"activeSprintCode"`
	TotalPoints          int                   `json:"totalPoints"`
	CompletedPoints      int                   `json:"completedPoints"`
	RemainingPoints      int                   `json:"remainingPoints"`
	AvgCycleTimeHrs      float64               `json:"avgCycleTimeHrs"`
	CycleTimeP50Hrs      float64               `json:"cycleTimeP50Hrs"`
	CycleTimeP85Hrs      float64               `json:"cycleTimeP85Hrs"`
	CycleTimeSampleSize  int                   `json:"cycleTimeSampleSize"`
	ActiveWipCount       int                   `json:"activeWipCount"`
	InFlowWipCount       int                   `json:"inFlowWipCount"`
	BlockedCount         int                   `json:"blockedCount"`
	ReviewCount          int                   `json:"reviewCount"`
	OldestReviewAgeHrs   float64               `json:"oldestReviewAgeHrs"`
	OldestBlockedAgeHrs  float64               `json:"oldestBlockedAgeHrs"`
	CompletedUniqueCount int                   `json:"completedUniqueCount"`
	CompletedEventsCount int                   `json:"completedEventsCount"`
	ReopenEventsCount    int                   `json:"reopenEventsCount"`
	CancelledCount       int                   `json:"cancelledCount"`
	RefactorRatioPct     float64               `json:"refactorRatioPct"`
	RtmCoveragePct       float64               `json:"rtmCoveragePct"`
	Burndown             []BurndownPoint       `json:"burndown"`
	Velocity             []SprintVelocityPoint `json:"velocity"`
}

type RTMRow struct {
	FRCode     string   `json:"frCode"`
	FRTitle    string   `json:"frTitle"`
	Priority   string   `json:"priority"`
	APICodes   []string `json:"apiCodes"`
	ERDCodes   []string `json:"erdCodes"`
	MockCodes  []string `json:"mockCodes"`
	TaskCodes  []string `json:"taskCodes"`
	DoneTasks  int      `json:"doneTasks"`
	TotalTasks int      `json:"totalTasks"`
	Status     string   `json:"status"`
}

type UpsertEpicInput struct {
	Code          string
	Title         string
	DescriptionMd string
	Status        string
	Priority      string
}

type UpsertSprintInput struct {
	Code           string
	Name           string
	GoalMd         string
	Status         string
	StartDate      string
	EndDate        string
	CapacityPoints int
	RetroSummaryMd string
	RetroActions   []string
}

type UpsertERDEntityInput struct {
	Code          string
	TableName     string
	DescriptionMd string
	RLSEnabled    bool
	Columns       []ERDColumn
	Indexes       []ERDIndex
	Relations     []ERDRelation
	PosX          int
	PosY          int
}

type UpsertAPIContractInput struct {
	Code             string
	Method           string
	Path             string
	Summary          string
	AuthPolicy       string
	RequestSchemaMd  string
	ResponseSchemaMd string
	ErrorCodes       []int
	FrCodes          []string
	ErdCodes         []string
}
