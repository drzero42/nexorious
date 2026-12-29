---
sidebar:
  order: 5
---

# Kubernetes / Helm

A Helm chart is published to `oci://ghcr.io/drzero42/charts` and built on the [bjw-s common library](https://bjw-s-labs.github.io/helm-charts/):

```bash
helm install nexorious oci://ghcr.io/drzero42/charts/nexorious \
  --set nexorious.igdbClientId=YOUR_CLIENT_ID \
  --set nexorious.igdbClientSecret=YOUR_CLIENT_SECRET \
  --set nexorious.postgresql.password="$(openssl rand -hex 16)"
```

**Choosing the database.** By default the chart runs PostgreSQL itself as a single StatefulSet. That's fine for trying Nexorious out, but for anything you care about, use the chart's [CloudNativePG](https://cloudnative-pg.io/) option instead: set `cnpg.enabled` and turn off the bundled PostgreSQL, and the chart creates a CloudNativePG `Cluster` and connects Nexorious to it. CloudNativePG handles major-version upgrades, failover and its own backups with point-in-time recovery, which the bundled StatefulSet leaves to you. It needs the CloudNativePG operator and its CRDs installed in the cluster first. The chart README's [CloudNativePG section](../../deploy/helm/README.md#cloudnativepg-recommended) has the values; to move an existing install over, see [Switching to CloudNativePG](#switching-to-cloudnativepg) below. You can also point the chart at a database you run yourself, including a CloudNativePG cluster you created ([Bring your own PostgreSQL](../../deploy/helm/README.md#bring-your-own-postgresql-eg-cloudnativepg)).

With the bundled PostgreSQL, a `db-role` initContainer first makes the app's own non-superuser database role (see [Database role](database-role.md)). By default the chart also adds a `migrate` initContainer that runs `nexorious migrate` before the main container serves traffic, so pending migrations are applied automatically on every deploy, after a [pre-migration backup](upgrading.md#the-pre-migration-backup) onto the storage volume — there's no manual migration step. See `deploy/helm/values.yaml` in the repository for the full set of chart values (including how to adjust or disable that initContainer).

## Switching to CloudNativePG

Switching an existing install from the bundled PostgreSQL to CloudNativePG starts a new, empty database, so you move your data with a backup and a restore.

Before you start:

- Install the [CloudNativePG operator](https://cloudnative-pg.io/documentation/current/installation_upgrade/) in the cluster.
- Pick a quiet moment. Changes made after the backup in step 1 are lost.
- Log `nexctl` in as an admin (`nexctl account login`).
- Keep `nexorious.dbEncryptionKey` (or `dbEncryptionKeyFrom`) exactly as it is. The stored sync credentials in the backup are encrypted with it.

1. **Take a backup.**

   ```bash
   nexctl backup create
   ```

   It's saved on the Nexorious storage volume, which the switch leaves alone. To keep a copy off the cluster as well, run `nexctl backup download <id>` with the id it printed.

2. **Switch the chart to CloudNativePG.** Add these values and run `helm upgrade`:

   ```yaml
   cnpg:
     enabled: true
   controllers:
     postgresql:
       enabled: false
   service:
     postgresql:
       enabled: false
   persistence:
     postgresql-data:
       enabled: false
   ```

   **This deletes the bundled database and its volume.** Nexorious starts on the new, empty CloudNativePG database and shows the setup screen. The pod waits until CloudNativePG has created the database, which can take a minute or two.

3. **Restore the backup.** List the backups on the storage volume, then restore the one from step 1:

   ```bash
   nexctl setup backups --url https://nexorious.example.com
   nexctl setup restore <filename> --url https://nexorious.example.com
   ```

   The filename is the backup id plus `.tar.gz`. You can also restore from the setup screen in the browser. When the restore is done, log in with your usual account.

If something goes wrong, you still have the backup on the storage volume (and the copy you downloaded): `nexctl setup restore --file <path>` uploads one.

> **Tip: keep the old database until the switch has worked.** Before step 2, run `helm upgrade` once with `persistence.postgresql-data.retain: true` added to your values. Helm then leaves the old database volume in place when step 2 turns it off. Once you're happy with the new database, delete it: `kubectl get pvc` shows it as the volume whose name ends in `-postgresql-data` (`nexorious-postgresql-data` for a release named `nexorious`), and `kubectl delete pvc <name>` removes it.
