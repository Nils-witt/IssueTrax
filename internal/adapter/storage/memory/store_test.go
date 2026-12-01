package memory_test

import (
	"testing"

	"nilswitt.dev/issuetrax/internal/adapter/storage/memory"
	"nilswitt.dev/issuetrax/internal/adapter/storage/storagetest"
	"nilswitt.dev/issuetrax/internal/core/service"
)

func TestContract(t *testing.T) {
	t.Parallel()

	storagetest.Run(t, func(t *testing.T) service.Repositories {
		t.Helper()

		s := memory.NewStore()

		return service.Repositories{
			Tx:                s,
			Projects:          memory.NewProjectRepository(s),
			ProjectMembers:    memory.NewProjectMemberRepository(s),
			StorageMembers:    memory.NewStorageMemberRepository(s),
			Issues:            memory.NewIssueRepository(s),
			Tags:              memory.NewTagRepository(s),
			Comments:          memory.NewCommentRepository(s),
			Attachments:       memory.NewAttachmentRepository(s),
			Storages:          memory.NewStorageRepository(s),
			ItemTypes:         memory.NewItemTypeRepository(s),
			Manufacturers:     memory.NewManufacturerRepository(s),
			HardwareModels:    memory.NewHardwareModelRepository(s),
			StorageItems:      memory.NewStorageItemRepository(s),
			AssetTagCounters:  memory.NewAssetTagCounterRepository(s),
			Users:             memory.NewUserRepository(s),
			Sessions:          memory.NewSessionRepository(s),
			APIKeys:           memory.NewAPIKeyRepository(s),
			Grants:            memory.NewGrantRepository(s),
			Owners:            memory.NewOwnerRepository(s),
			Audit:             memory.NewAuditRepository(s),
			PushSubscriptions: memory.NewPushSubscriptionRepository(s),
		}
	})
}
