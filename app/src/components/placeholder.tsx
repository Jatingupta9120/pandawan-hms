import { Body, Screen, Title } from './ui';

/** Temporary screen body until the owning module is built. */
export function Placeholder({ title, owner }: { title: string; owner: string }) {
  return (
    <Screen>
      <Title>{title}</Title>
      <Body muted>Coming soon — built by the {owner} module.</Body>
    </Screen>
  );
}
