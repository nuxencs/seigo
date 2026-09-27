package automation

import (
	"context"
	"strings"
)

func (service *Service) runContext(ctx context.Context, request reconcileRequest) RunContext {
	result := RunContext{Event: request.eventName, WebhookEvents: request.events, TargetedItems: len(request.hints), FallbackReason: request.fallbackReason}
	if service.connections == nil {
		return result
	}
	servers, err := service.connections.List(ctx)
	if err != nil {
		return result
	}
	for _, server := range servers {
		if server.ID == request.connectionID {
			result.ConnectionName = server.Name
		}
		for _, hint := range request.hints {
			if hint.ConnectionID != server.ID {
				continue
			}
			target := RunTarget{Server: server.Name, Account: hint.AccountName, ItemID: hint.RemoteItemID, Title: request.itemTitles[hint]}
			for _, account := range server.Accounts {
				if (hint.AccountRemoteID != "" && account.RemoteID == hint.AccountRemoteID) || (hint.AccountRemoteID == "" && strings.EqualFold(account.Name, hint.AccountName)) {
					target.Account = account.Name
					break
				}
			}
			if target.Account == "" {
				target.Account = hint.AccountRemoteID
			}
			result.Targets = append(result.Targets, target)
		}
	}
	return result
}
