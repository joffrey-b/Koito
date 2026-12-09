import type { Ranked } from "api/api";
import Image from "../primitives/Image";
import {
  formatTimeListened,
  timeUnitLabel,
  type TimeUnit,
} from "~/hooks/useTimeUnit";

const numberFormatter = new Intl.NumberFormat();

// "12 plays", plus "(3.5 hours)" in the chosen unit when time is included.
function playsText(listens: number, seconds: number, timeUnit?: TimeUnit) {
  const plays = `${numberFormatter.format(listens)} play${listens === 1 ? "" : "s"}`;
  if (!timeUnit) return plays;
  const time = formatTimeListened(Math.floor(seconds / 60), timeUnit);
  return `${plays} (${time} ${timeUnitLabel(timeUnit, time)})`;
}

type TopItemProps<T> = {
  title: string;
  imageSrc: string;
  items: Ranked<T>[];
  getLabel: (item: T) => string;
  // The unit to show time listened in; time is not shown when unset.
  timeUnit?: TimeUnit;
  // A word about an item, e.g. an artist's favourite song, shown after its plays; top tells
  // whether the item is the first one, shown larger, with room for more words.
  getNote?: (item: T, top: boolean) => string | undefined;
};

export function RewindTopItem<
  T extends {
    id: string | number;
    listen_count: number;
    time_listened: number;
  },
>({ title, imageSrc, items, getLabel, timeUnit, getNote }: TopItemProps<T>) {
  const [top, ...rest] = items;

  if (!top) return null;

  const titlesizeclass =
    getLabel(top.item).length > 28
      ? "text-xl lg:text-2xl"
      : "text-2xl lg:text-4xl";

  // const titlesizeclass = true ? "text-xl lg:text-2xl" : "text-2xl lg:text-4xl";

  return (
    <div className="flex flex-col sm:flex-row gap-5">
      <div className="rewind-top-item-image min-w-[210px]">
        <Image size={210} src={imageSrc} alt={title} />
      </div>

      <div className="flex flex-col gap-1">
        <h5 className="-mb-1 uppercase text-(--color-fg-secondary)">{title}</h5>

        <div className="flex items-center gap-2">
          <div className="flex flex-col items-start mb-2">
            <h5
              className={`${titlesizeclass} font-semibold mb-2 mt-2 max-w-100 wrap-normal`}
            >
              {getLabel(top.item)}
            </h5>
            <span className="text-(--color-fg-secondary) -mt-2 text-sm">
              {playsText(top.item.listen_count, top.item.time_listened, timeUnit)}
            </span>
            {getNote?.(top.item, true) && (
              <span className="text-(--color-fg-secondary) text-sm">
                {getNote(top.item, true)}
              </span>
            )}
          </div>
        </div>

        {rest.map((e) => (
          <div key={e.item.id} className="text-sm max-w-90 wrap-normal">
            {getLabel(e.item)}
            <span className="text-(--color-fg-secondary)">
              {` - ${playsText(e.item.listen_count, e.item.time_listened, timeUnit)}`}
              {getNote?.(e.item, false) && ` · ${getNote(e.item, false)}`}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
