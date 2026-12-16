package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// mongoStore reads and writes the Open5GS "subscribers" collection.
type mongoStore struct {
	client *mongo.Client
	coll   *mongo.Collection
}

func NewMongoStore(uri, db string) (*mongoStore, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(3 * time.Second))
	if err != nil {
		return nil, err
	}
	return &mongoStore{client: client, coll: client.Database(db).Collection("subscribers")}, nil
}

func (m *mongoStore) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }

func (m *mongoStore) Ping(ctx context.Context) error { return m.client.Ping(ctx, nil) }

// subDoc mirrors the parts of an Open5GS subscriber document that the API exposes.
type subDoc struct {
	IMSI  string     `bson:"imsi"`
	AMBR  ambrDoc    `bson:"ambr"`
	Slice []sliceDoc `bson:"slice"`
}

type sliceDoc struct {
	SST     int          `bson:"sst"`
	SD      string       `bson:"sd,omitempty"`
	Session []sessionDoc `bson:"session"`
}

type sessionDoc struct {
	Name string `bson:"name"`
}

type ambrDoc struct {
	Downlink bitrate `bson:"downlink"`
	Uplink   bitrate `bson:"uplink"`
}

type bitrate struct {
	Value int64 `bson:"value"`
	Unit  int   `bson:"unit"` // 0=bps 1=Kbps 2=Mbps 3=Gbps 4=Tbps
}

func (b bitrate) String() string {
	units := []string{"bps", "Kbps", "Mbps", "Gbps", "Tbps"}
	v, u := float64(b.Value), b.Unit
	for v >= 1000 && u < len(units)-1 {
		v /= 1000
		u++
	}
	if u < 0 || u >= len(units) {
		return fmt.Sprintf("%d (unit %d)", b.Value, b.Unit)
	}
	return fmt.Sprintf("%g %s", v, units[u])
}

func (d subDoc) public() Subscriber {
	s := Subscriber{IMSI: d.IMSI, AMBRDown: d.AMBR.Downlink.String(), AMBRUp: d.AMBR.Uplink.String(), Slices: []Slice{}}
	for _, sl := range d.Slice {
		out := Slice{SST: sl.SST, SD: sl.SD, DNNs: []string{}}
		for _, se := range sl.Session {
			out.DNNs = append(out.DNNs, se.Name)
		}
		s.Slices = append(s.Slices, out)
	}
	return s
}

// noKeys keeps K and OPc inside the database: they are never even read.
var noKeys = bson.M{"security": 0}

func (m *mongoStore) List(ctx context.Context) ([]Subscriber, error) {
	cur, err := m.coll.Find(ctx, bson.M{}, options.Find().SetProjection(noKeys))
	if err != nil {
		return nil, err
	}
	var docs []subDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	subs := make([]Subscriber, 0, len(docs))
	for _, d := range docs {
		subs = append(subs, d.public())
	}
	return subs, nil
}

func (m *mongoStore) Get(ctx context.Context, imsi string) (Subscriber, error) {
	var d subDoc
	err := m.coll.FindOne(ctx, bson.M{"imsi": imsi}, options.FindOne().SetProjection(noKeys)).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Subscriber{}, ErrNotFound
	}
	if err != nil {
		return Subscriber{}, err
	}
	return d.public(), nil
}

// Add inserts a subscriber in the same document format that open5gs-dbctl uses.
func (m *mongoStore) Add(ctx context.Context, n NewSubscriber) error {
	count, err := m.coll.CountDocuments(ctx, bson.M{"imsi": n.IMSI})
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrExists
	}

	ambr := bson.M{
		"downlink": bson.M{"value": 1000000000, "unit": 0},
		"uplink":   bson.M{"value": 1000000000, "unit": 0},
	}
	session := bson.M{
		"_id":  bson.NewObjectID(),
		"name": n.DNN,
		"type": 3, // IPv4v6
		"qos": bson.M{
			"index": 9,
			"arp": bson.M{
				"priority_level":            8,
				"pre_emption_capability":    1,
				"pre_emption_vulnerability": 2,
			},
		},
		"ambr":     ambr,
		"pcc_rule": bson.A{},
	}
	doc := bson.M{
		"schema_version": 1,
		"imsi":           n.IMSI,
		"msisdn":         bson.A{},
		"imeisv":         bson.A{},
		"mme_host":       bson.A{},
		"mm_realm":       bson.A{},
		"purge_flag":     bson.A{},
		"slice": bson.A{bson.M{
			"_id":               bson.NewObjectID(),
			"sst":               n.SST,
			"default_indicator": true,
			"session":           bson.A{session},
		}},
		"security": bson.M{
			"k":   strings.ToUpper(n.K),
			"op":  nil,
			"opc": strings.ToUpper(n.OPc),
			"amf": "8000",
		},
		"ambr":                        ambr,
		"access_restriction_data":     32,
		"network_access_mode":         0,
		"subscriber_status":           0,
		"operator_determined_barring": 0,
		"subscribed_rau_tau_timer":    12,
		"__v":                         0,
	}
	_, err = m.coll.InsertOne(ctx, doc)
	return err
}
