// Prototype E keeps trial data while sharing the accepted production layout.
import { PeopleTable } from "../components/PeopleTable";
import type { VariantProps } from "./PeoplePage.prototype";
import "./people-page.css";

export function PeoplePillsPrototype({ people, accounts, assign, remove }: VariantProps) {
  return <section aria-label="People and linked accounts" className="panel">
    <PeopleTable
      accounts={accounts}
      onLink={async (personID, accountID) => assign(accountID, personID)}
      onRemove={remove}
      onUnlink={async (personID, mappingID) => {
        const mapping = people.find((person) => person.id === personID)?.mappings.find((entry) => entry.id === mappingID);
        if (mapping) assign(mapping.account.id, "");
      }}
      people={people}
    />
  </section>;
}
