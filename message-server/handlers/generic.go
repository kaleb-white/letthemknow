package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/utils"
)

func GenericReadHandler[
	N any,
	S interfaces.ReadEnabledStore[N],
](
	store S,
	getenv func(string) string,
	logSource string,
	typeName string,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// This should already be checked by HasSlugs middleware
			id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)

			// Perform request to store
			obj, err := ReadFromStoreWithContext(id, store, getenv)

			// Parse result
			if err != nil {
				e := fmt.Sprintf("Failure while reading %s: %s", typeName, err.Error())
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(err.Error(), err.Status(), w, r)
				return
			}

			encodeErr := utils.Encode(w, r, http.StatusOK, obj)
			if encodeErr != nil {
				e := fmt.Sprintf("Failed to encode %s for read: %s", typeName, encodeErr.Error())
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusInternalServerError, w, r)
			}

			log.Log(logSource, utils.AttributeLog(fmt.Sprintf("Read %s with id %d", typeName, id), r), log.INFO)
		},
	)
}

func GenericDeleteHandler[
	N any,
	S interfaces.DeleteEnabledStore[N],
](
	store S,
	getenv func(string) string,
	logSource string,
	typeName string,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// This should already be checked by HasSlugs middleware
			id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)

			// Perform request to store
			timeoutDur := utils.ConfiguredDuration("SQLITE_DELETE_TIMEOUT", getenv)
			ctx, cancel := context.WithTimeout(context.Background(), timeoutDur)
			defer cancel()
			Id, err := store.Delete(ctx, id)

			// Parse result
			if err != nil {
				e := fmt.Sprintf("Failure while reading %s: %s", typeName, err.Error())
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(err.Error(), err.Status(), w, r)
				return
			}

			resp := models.IdResponse{
				Id: Id,
			}
			encodeErr := utils.Encode(w, r, http.StatusOK, resp)
			if encodeErr != nil {
				e := fmt.Sprintf("Failed to encode %s during delete", typeName)
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusInternalServerError, w, r)
			}

			log.Log(logSource, utils.AttributeLog(fmt.Sprintf("Deleted %s with id %d", typeName, id), r), log.INFO)
		},
	)

}

func GenericWriteHandler[
	N any,
	M interfaces.IdentifiableValidatable[N],
	S interfaces.WriteEnabledStore[N],
](
	store S,
	getenv func(string) string,
	logSource string,
	typeName string,
	beforeWrite func(M, *http.Request),
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// Decode JSON body
			obj, decodeErr := utils.Decode[N](r)
			if decodeErr != nil {
				e := fmt.Sprintf("Failed to decode request body while writing %s: %s", typeName, decodeErr.Error())
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusBadRequest, w, r)
				return
			}

			// Validate input
			var objPtr M = &obj
			if err, errs := objPtr.Validate(); err {
				e := utils.PrettyPrintErrors(errs)
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusBadRequest, w, r)
				return
			}

			beforeWrite(&obj, r)

			Id, err := WriteToStoreWithContext(objPtr, store, getenv)
			if err != nil {
				e := err.Error()
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, err.Status(), w, r)
				return
			}

			resp := models.IdResponse{
				Id: Id,
			}
			encodeErr := utils.Encode(w, r, http.StatusOK, resp)
			if encodeErr != nil {
				e := "Failed to encode return object"
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusInternalServerError, w, r)
			}

			log.Log(logSource, utils.AttributeLog(fmt.Sprintf("Wrote %s with id %d", typeName, Id), r), log.INFO)
		},
	)
}

func GenericWriteByIdHandler[
	N any,
	M interfaces.IdentifiableValidatable[N],
	S interfaces.ReadWriteEnabledStore[N],
](
	store S,
	getenv func(string) string,
	logSource string,
	typeName string,
	beforeWrite func(*N, *http.Request),
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// This should already be checked by HasSlugs middleware
			id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)

			// Check existence
			_, err := ReadFromStoreWithContext(id, store, getenv)
			if err != nil {
				utils.EncodeHttpError(err.Error(), err.Status(), w, r)
				return
			}

			// Decode JSON body
			obj, decodeErr := utils.Decode[N](r)
			if decodeErr != nil {
				e := fmt.Sprintf("Failed to decode request body while writing %s: %s", typeName, decodeErr.Error())
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusBadRequest, w, r)
				return
			}

			// Validate input
			var objPtr M = &obj
			if err, errs := objPtr.ValidateChange(); err {
				e := utils.PrettyPrintErrors(errs)
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusBadRequest, w, r)
				return
			}

			beforeWrite(&obj, r)

			// Overwrite id for store
			objPtr.SetId(id)

			Id, err := WriteToStoreWithContext(objPtr, store, getenv)
			if err != nil {
				e := err.Error()
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, err.Status(), w, r)
				return
			}

			rObj := models.IdResponse{
				Id: Id,
			}
			encodeErr := utils.Encode(w, r, http.StatusOK, rObj)
			if encodeErr != nil {
				e := "Failed to encode return object"
				log.Log(logSource, utils.AttributeLog(e, r), log.INFO)
				utils.EncodeHttpError(e, http.StatusInternalServerError, w, r)
			}

			log.Log(logSource, utils.AttributeLog(fmt.Sprintf("Wrote %s with id %d", typeName, Id), r), log.INFO)
		},
	)
}
