# Nomes antigos que continuam aceitos

Quando algo é renomeado, o código aceita o nome antigo e o novo, e o par entra aqui. Tudo sai de uma vez, quando o dono julgar que todos migraram.

| Onde | Nome antigo | Nome novo | Observação |
|---|---|---|---|
| Painel, query string de "Quem está usando" | `?inactive=1` | `?status=inactive` | O antigo somava os inativos à lista; o novo lista só os inativos. O painel lê o antigo como o novo quando não há `status`. Código: `panel/app/dashboard/peers/device-filters.ts`. |
