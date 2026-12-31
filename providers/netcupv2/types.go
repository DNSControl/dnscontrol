package netcupv2

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

type apiEnvelope[T any] struct {
	Success  bool         `json:"success"`
	Errors   []apiMessage `json:"errors"`
	Messages []apiMessage `json:"messages"`
	Meta     *apiMeta     `json:"meta"`
	Result   T            `json:"result"`
}

type apiMessage struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiMeta struct {
	Sort       *apiSort       `json:"sort"`
	Pagination *apiPagination `json:"pagination"`
}

type apiSort struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

type apiPagination struct {
	Page         int `json:"page"`
	PerPage      int `json:"perPage"`
	TotalEntries int `json:"totalEntries"`
	PreviousPage int `json:"previousPage"`
	NextPage     int `json:"nextPage"`
	LastPage     int `json:"lastPage"`
}

type apiDomain struct {
	ID           int    `json:"id"`
	FQDN         string `json:"fqdn"`
	IsDnsManaged bool   `json:"isDnsManaged"`
}

type apiRevision struct {
	Identifier string `json:"identifier"`
	CreatedAt  string `json:"createdAt"`
	ModifiedAt string `json:"modifiedAt"`
	State      string `json:"state"`
	Serial     *int   `json:"serial"`
}

type apiRecord struct {
	Identifier string `json:"identifier"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Rdata      string `json:"rdata"`
	TTL        *int   `json:"ttl"`
	Immutable  bool   `json:"immutable"`
}

type apiRecordInput struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Rdata string `json:"rdata"`
	TTL   int    `json:"ttl"`
}

type apiChangesetRequest struct {
	AutoCommit bool             `json:"autoCommit"`
	Strict     bool             `json:"strict"`
	Create     []apiRecordInput `json:"create,omitempty"`
	Delete     []apiRecordInput `json:"delete,omitempty"`
}

func toRecordConfig(dc *models.DomainConfig, rec *apiRecord) (*models.RecordConfig, error) {
	if rec.TTL == nil || *rec.TTL < 0 {
		return nil, fmt.Errorf("netcup_v2: record %s %s has invalid TTL", rec.Name, rec.Type)
	}
	rc, err := dc.NewRecordConfigParse(dc.LabelFromShort(rec.Name), uint32(*rec.TTL), rec.Type, rec.Rdata)
	if err != nil {
		return nil, err
	}
	rc.Original = rec
	return rc, nil
}

func fromRecordConfig(rc *models.RecordConfig) apiRecordInput {
	return apiRecordInput{
		Name:  rc.GetLabel(),
		Type:  rc.Type,
		Rdata: rc.GetRDATA().String(),
		TTL:   int(rc.TTL),
	}
}

func toDeleteInput(rc *models.RecordConfig) apiRecordInput {
	if native, ok := rc.Original.(*apiRecord); ok && native != nil && native.TTL != nil {
		return apiRecordInput{
			Name:  native.Name,
			Type:  native.Type,
			Rdata: native.Rdata,
			TTL:   *native.TTL,
		}
	}
	return fromRecordConfig(rc)
}
