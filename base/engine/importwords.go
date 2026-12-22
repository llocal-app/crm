package engine

import "maps"

// Words are what other systems call an app's objects and fields, where a name alone doesn't
// say, each without case, spaces or underscores. Own is what a word means of one object where it
// means another thing elsewhere.
type Words struct {
	Objects, Fields map[string]string
	Own             map[string]map[string]string
}

func (e *Engine) Words(w Words) {
	maps.Copy(e.words.Objects, w.Objects)
	maps.Copy(e.words.Fields, w.Fields)
	maps.Copy(e.words.Own, w.Own)
}

func importWords() Words {
	return Words{
		Objects: map[string]string{"note": "activity", "call": "activity", "email": "activity", "meeting": "activity", "engagement": "activity", "activity": "activity",
			"activityhistory": "activity", "interaction": "activity", "comment": "activity", "emailmessage": "activity",
			"attachment": "file", "file": "file", "contentdocument": "file", "contentversion": "file", "document": "file"},
		Fields: map[string]string{"stage": "stage_id", "stagename": "stage_id", "pipelinestage": "stage_id", "emailaddress": "email", "phonenumber": "phone",
			"mobilephone": "mobile", "cellphone": "mobile", "owner": "owner_id", "ownerid": "owner_id", "owneremail": "owner_id",
			"assignee": "owner_id", "assigneeid": "owner_id", "assignedto": "owner_id", "recordowner": "owner_id", "domain": "website", "url": "website", "zip": "postal_code", "zipcode": "postal_code",
			"postcode": "postal_code", "postalcode": "postal_code", "body": "body", "description": "description", "content": "body", "text": "body", "comment": "body",
			"type": "kind", "activitytype": "kind", "engagementtype": "kind", "date": "occurred_at", "activitydate": "occurred_at", "timestamp": "occurred_at",
			"createddate": "occurred_at", "calldurationinseconds": "duration_seconds", "duration": "duration_seconds", "calldisposition": "outcome",
			"whatid": "on", "whoid": "on", "parentid": "on", "relatedto": "on", "associatedrecord": "on", "linkedentityid": "on", "filename": "name", "title": "name",
			"fullname": "_name", "personname": "_name", "cell": "mobile", "cellnumber": "mobile", "mobilenumber": "mobile", "mobile": "mobile",
			"jobtitle": "title", "position": "title", "notes": "description", "note": "description", "comments": "description",
			"tel": "phone", "telephone": "phone", "mail": "email", "emailaddr": "email", "web": "website", "webaddress": "website", "homepage": "website",
			"messagedate": "occurred_at", "startdatetime": "occurred_at", "activitydatetime": "occurred_at", "enddatetime": "ends_at", "fromaddress": "from", "toaddress": "to",
			"ccaddress": "cc", "incoming": "direction", "htmlbody": "body"},
		Own: map[string]map[string]string{},
	}
}
