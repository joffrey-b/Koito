interface Props {
  figure: string;
  text: string;
  // Makes the text a button, e.g. to switch the time unit.
  onClick?: () => void;
  title?: string;
}

export default function RewindStatText(props: Props) {
  return (
    <div className="flex items-baseline gap-1.5">
      <div className="w-23 text-end shrink-0">
        <span
          className="
            relative inline-block
            text-2xl font-semibold
          "
        >
          <span
            className="
              absolute inset-0
              -translate-x-2 translate-y-8
              bg-(--color-primary)
              z-0
              h-0.5
            "
            aria-hidden
          />
          <span className="relative z-1">{props.figure}</span>
        </span>
      </div>
      {props.onClick ? (
        <button
          type="button"
          onClick={props.onClick}
          title={props.title}
          className="text-sm cursor-pointer underline decoration-dotted underline-offset-4 decoration-(--color-fg-tertiary)"
        >
          {props.text}
        </button>
      ) : (
        <span className="text-sm">{props.text}</span>
      )}
    </div>
  );
}
