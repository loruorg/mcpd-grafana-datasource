import React, { type ReactNode, useId } from 'react';

interface Props {
  name: string;
  children: (id: string) => ReactNode;
}

/** Names a select box for screen readers: the ones of Grafana take the id of a label and no `aria-label`. */
export function Named({ name, children }: Props) {
  const id = useId();
  return (
    <>
      <span id={id} hidden>
        {name}
      </span>
      {children(id)}
    </>
  );
}
