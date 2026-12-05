import React, { useState } from "react";
import { Button, Card, InputGroup, TextField, Tooltip } from "@heroui/react";
import { useTranslation } from "react-i18next";
import { FaFilter, FaSync, FaTimes } from "react-icons/fa";
import { PageContainer } from "@/components/PageContainer";
import { PageHeader } from "@/components/PageHeader";
import { PackagesSection } from "@/components/PackagesSection";
import { COMPONENT_STYLES } from "@/constants/componentStyles";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";
import { readCurrentVersionName } from "@/utils/currentVersion";
import {
  ResourcePackagesProvider,
  useResourcePackages,
} from "@/utils/resourcePackages";

// PackagesPage lists the packages installed in the current instance (mods,
// add-ons, packs and worlds of LeviMC and CurseForge), with what each
// installed, and uninstalls them.
const PackagesPage: React.FC = () => {
  const instanceName = readCurrentVersionName();
  return (
    <ResourcePackagesProvider instanceName={instanceName}>
      <PackagesPageContent instanceName={instanceName} />
    </ResourcePackagesProvider>
  );
};

const PackagesPageContent: React.FC<{ instanceName: string }> = ({
  instanceName,
}) => {
  const { t } = useTranslation();
  const [query, setQuery] = useState("");
  const { refresh, loading } = useResourcePackages();

  return (
    <PageContainer className={LAYOUT.LIST_PAGE.PAGE}>
      <Card className={cn(LAYOUT.LIST_PAGE.HEADER, LAYOUT.GLASS_CARD.BASE)}>
        <Card.Content className="p-6 flex flex-col gap-6">
          <PageHeader
            title={t("contentpage.packages")}
            description={instanceName || t("contentpage.none")}
            endContent={
              <Tooltip>
                <Button
                  isIconOnly
                  aria-label={t("common.refresh")}
                  onPress={() => void refresh()}
                  isDisabled={loading}
                  variant={"secondary"}
                  className={cn(
                    "rounded-full",
                    "bg-surface-secondary text-foreground dark:text-zinc-200",
                  )}
                >
                  <FaSync className={loading ? "animate-spin" : ""} size={18} />
                </Button>
                <Tooltip.Content>{t("common.refresh")}</Tooltip.Content>
              </Tooltip>
            }
          />
          <TextField
            aria-label={t("common.search_placeholder")}
            className={cn(
              "group",
              COMPONENT_STYLES.input.mainWrapper,
              "w-full md:max-w-xs",
            )}
            value={query}
            onChange={setQuery}
          >
            <InputGroup
              className={cn(
                COMPONENT_STYLES.input.inputWrapper,
                COMPONENT_STYLES.input.innerWrapper,
                "rounded-full",
              )}
            >
              <InputGroup.Prefix>
                <FaFilter className="text-muted" />
              </InputGroup.Prefix>
              <InputGroup.Input
                placeholder={t("common.search_placeholder")}
                className={COMPONENT_STYLES.input.input}
              />
              <InputGroup.Suffix>
                {query && (
                  <button
                    type="button"
                    aria-label={t("audit.mods.clear_search")}
                    onClick={() => setQuery("")}
                  >
                    <FaTimes />
                  </button>
                )}
              </InputGroup.Suffix>
            </InputGroup>
          </TextField>
        </Card.Content>
      </Card>

      <PackagesSection
        instanceName={instanceName}
        query={query}
        onChanged={refresh}
      />
    </PageContainer>
  );
};

export default PackagesPage;
