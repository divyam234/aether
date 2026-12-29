import { useState } from "react";
import { ArrowLeft } from "@gravity-ui/icons";
import { $api } from "@/api/client";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { DiscoveryPosterCard } from "@/components/media/DiscoveryPosterCard";
import {
  Button,
  ButtonLink,
  EmptyState,
  PageHeader,
} from "@/components/ui/primitives";

const PAGE_SIZE = 24;

export function ShelfPage({ shelfId }: { shelfId: string }) {
  const { openCatalogItem, materializingId } = useMaterializeCatalog();
  const [visibleCount, setVisibleCount] = useState(PAGE_SIZE);

  const { data: exploreData } = $api.useSuspenseQuery(
    "get",
    "/discover/explore",
  );

  const shelf = exploreData.shelves.find((s) => s.id === shelfId) ?? null;
  const items = shelf?.items ?? [];
  const visibleItems = items.slice(0, visibleCount);
  const hasMore = visibleCount < items.length;

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <div className="flex items-center gap-3">
        <ButtonLink to="/" variant="surface" size="icon" aria-label="Back to Home">
          <ArrowLeft className="w-4 h-4" />
        </ButtonLink>
        <div className="min-w-0 flex-1">
          <PageHeader
            title={shelf?.title ?? "Shelf"}
            subtitle={
              shelf?.subtitle ??
              (items.length > 0 ? `${items.length} titles` : undefined)
            }
          />
        </div>
      </div>

      {!shelf || items.length === 0 ? (
        <EmptyState
          message="No titles found for this shelf."
          action={
            <ButtonLink to="/" variant="surface" size="sm">
              Back to Home
            </ButtonLink>
          }
        />
      ) : (
        <div className="space-y-8">
          <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
            {visibleItems.map((item) => (
              <DiscoveryPosterCard
                key={item.id}
                item={item}
                busy={materializingId === item.id}
                onOpen={(di) => void openCatalogItem(di)}
              />
            ))}
          </div>

          {hasMore && (
            <div className="flex justify-center pt-2">
              <Button
                variant="surface"
                size="md"
                onClick={() => setVisibleCount((c) => c + PAGE_SIZE)}
              >
                Load More ({items.length - visibleItems.length} remaining)
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
