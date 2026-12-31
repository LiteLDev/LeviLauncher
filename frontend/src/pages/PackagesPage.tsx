import React, { useState } from "react";
import { useTranslation } from "react-i18next";
import { UpdateAllButton } from "@/components/UpdateAllButton";
import { PageContainer } from "@/components/PageContainer";
import { PackagesSection } from "@/components/PackagesSection";
import {
  ResourcePageHeader,
  ResourceRefreshButton,
  ResourceSearchInput,
} from "@/components/ResourcePageHeader";
import { LAYOUT } from "@/constants/layout";
import { useFreshResourcePackages } from "@/utils/resourcePackages";
import { usePackageUpdates } from "@/hooks/usePackageUpdates";

// PackagesPage lists the packages installed in the current instance (mods,
// add-ons, packs and worlds of LeviMC and CurseForge) as their markets
// describe them, with what each installed, and uninstalls them.
const PackagesPage: React.FC = () => {
  const { t } = useTranslation();
  const [query, setQuery] = useState("");
  const { packages, refresh, loading, instanceName } = useFreshResourcePackages();
  const pkgUpdates = usePackageUpdates(instanceName);

  return (
    <PageContainer className={LAYOUT.LIST_PAGE.PAGE}>
      <ResourcePageHeader
        title={t("contentpage.packages")}
        count={packages.length}
        actions={
          <>
            <ResourceSearchInput
              value={query}
              onChange={setQuery}
              className="w-36 min-w-0 lg:w-52"
            />
            <UpdateAllButton
              count={pkgUpdates.updatablePackages.length}
              task={pkgUpdates.updateTask}
              onPress={pkgUpdates.updateAllPackages}
            />
            <ResourceRefreshButton
              spinning={loading || pkgUpdates.checking}
              isDisabled={loading}
              onPress={() => {
                void refresh({ markets: true });
                void pkgUpdates.recheck();
              }}
            />
          </>
        }
      />

      <PackagesSection
        instanceName={instanceName}
        query={query}
        onChanged={() => refresh()}
        updatesByIdentifier={pkgUpdates.updatesByIdentifier}
        onUpdatePackage={pkgUpdates.updatePackage}
        isPackageUpdating={pkgUpdates.isPackageUpdating}
      />
    </PageContainer>
  );
};

export default PackagesPage;
