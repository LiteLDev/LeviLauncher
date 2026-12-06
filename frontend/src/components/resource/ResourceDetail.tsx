import React from "react";
import { Card, Tabs } from "@heroui/react";
import { BalancedTabList } from "@/components/BalancedTabList";
import { LAYOUT } from "@/constants/layout";
import { cn } from "@/utils/cn";

/**
 * ResourceDetailHero is the head of a resource's detail page: its icon,
 * name, a line of facts (separated by dots), chips and description, with
 * the page's actions (aside) on the right.
 */
export const ResourceDetailHero: React.FC<{
  icon: React.ReactNode;
  title: React.ReactNode;
  /** Facts shown on one line, separated by dots; null ones are left out. */
  meta?: React.ReactNode[];
  chips?: React.ReactNode;
  description?: React.ReactNode;
  aside?: React.ReactNode;
  className?: string;
}> = ({ icon, title, meta, chips, description, aside, className }) => {
  const facts = (meta || []).filter((m) => m !== null && m !== undefined && m !== false);
  return (
    <Card className={cn(LAYOUT.GLASS_CARD.BASE, className)}>
      <Card.Content className="p-6">
        <div className="flex flex-col md:flex-row gap-6">
          <div className="shrink-0">{icon}</div>
          <div className="flex min-w-0 flex-col grow gap-3">
            <h1 className="text-3xl sm:text-4xl font-black tracking-tight text-foreground dark:text-zinc-100 pb-1 break-words">
              {title}
            </h1>
            {facts.length > 0 ? (
              <div className="flex items-center gap-3 text-muted dark:text-zinc-400 text-sm flex-wrap">
                {facts.map((fact, i) => (
                  <React.Fragment key={i}>
                    {i > 0 ? (
                      <span
                        className="w-1 h-1 rounded-full bg-surface-quaternary"
                        aria-hidden="true"
                      />
                    ) : null}
                    {fact}
                  </React.Fragment>
                ))}
              </div>
            ) : null}
            {chips ? <div className="flex flex-wrap gap-2 mt-1">{chips}</div> : null}
            {description ? (
              <div className="text-muted dark:text-zinc-400 mt-4 text-sm leading-relaxed max-w-4xl">
                {description}
              </div>
            ) : null}
          </div>
          {aside ? (
            <div className="flex flex-col gap-3 min-w-[240px] md:border-l md:border-border md:pl-8 justify-center">
              {aside}
            </div>
          ) : null}
        </div>
      </Card.Content>
    </Card>
  );
};

export type ResourceDetailTab = {
  id: string;
  label: React.ReactNode;
  content: React.ReactNode;
};

/**
 * ResourceDetailTabs is the body of a resource's detail page: its tabs
 * (the description, then what the page adds: files, members...).
 */
export const ResourceDetailTabs: React.FC<{
  ariaLabel: string;
  tabs: ResourceDetailTab[];
  selectedKey: string;
  onSelectionChange: (key: string) => void;
  containerRef?: React.Ref<HTMLDivElement>;
  contentClassName?: string;
}> = ({ ariaLabel, tabs, selectedKey, onSelectionChange, containerRef, contentClassName }) => (
  <Card className={LAYOUT.GLASS_CARD.BASE}>
    <Card.Content className={cn("p-6", contentClassName)}>
      <div ref={containerRef} className="flex w-full flex-col scroll-mt-24">
        <Tabs
          selectedKey={selectedKey}
          onSelectionChange={(key) => onSelectionChange(String(key))}
          variant="secondary"
        >
          <Tabs.ListContainer>
            <BalancedTabList
              aria-label={ariaLabel}
              className={"gap-6 w-full relative rounded-none p-0 border-b border-border mb-6"}
            >
              {tabs.map((tab) => (
                <Tabs.Tab
                  key={tab.id}
                  id={tab.id}
                  className={
                    "group-data-[selected]:text-brand-600 dark:group-data-[selected]:text-brand-500 font-bold"
                  }
                >
                  {tab.label}
                  <Tabs.Indicator className={"w-full bg-accent h-[3px]"} />
                </Tabs.Tab>
              ))}
            </BalancedTabList>
          </Tabs.ListContainer>
          {tabs.map((tab) => (
            <Tabs.Panel key={tab.id} id={tab.id}>
              {tab.content}
            </Tabs.Panel>
          ))}
        </Tabs>
      </div>
    </Card.Content>
  </Card>
);
