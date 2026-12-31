import * as React from "react";
import { useNavigate } from "react-router-dom";
import { PlayersDataTable } from "@/components/players-data-table";
import { PlayerDialog } from "@/components/player-dialog";
import { DeletePlayerDialog } from "@/components/delete-player-dialog";
import { useClub } from "@/context/ClubContext";
import { usePermissions } from "@/hooks/use-permissions";
import { useOpenFromQuery } from "@/hooks/use-open-from-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { ShieldIcon } from "lucide-react";
import type { Player, Role } from "@/types/player";
import { toast } from "sonner";
import { useOnChange } from "@/hooks/use-on-change";
import { useLoad } from "@/hooks/use-load";

function PlayersPage() {
  const navigate = useNavigate();
  const { activeClub } = useClub();
  const { canCreate, canUpdate, canDelete } = usePermissions(activeClub?.id ?? null);
  const [players, setPlayers] = React.useState<Player[]>([]);
  const [roles, setRoles] = React.useState<Role[]>([]);
  const [isLoading, setIsLoading] = React.useState(true);
  const [isRolesLoading, setIsRolesLoading] = React.useState(true);
  const [rolesForbidden, setRolesForbidden] = React.useState(false);
  const [isDialogOpen, setIsDialogOpen] = React.useState(false);
  const [isDeleteDialogOpen, setIsDeleteDialogOpen] = React.useState(false);
  const [selectedPlayer, setSelectedPlayer] = React.useState<Player | null>(
    null
  );
  const [playerToDelete, setPlayerToDelete] = React.useState<Player | null>(
    null
  );
  // „Das bin ich“ nur, solange der Benutzer im Club noch keinen Spieler hat.
  const [hasOwnPlayer, setHasOwnPlayer] = React.useState(true);
  const [linkMePreset, setLinkMePreset] = React.useState(false);
  // ?einladen=1 ohne nicht verknüpften Spieler: nach dem Anlegen gleich dessen
  // Dialog mit dem Einladen öffnen.
  const [inviteAfterCreate, setInviteAfterCreate] = React.useState(false);
  const [playerToInvite, setPlayerToInvite] = React.useState<Player | null>(null);

  const loadPlayers = React.useCallback(async () => {
    if (!activeClub) return;
    try {
      const response = await fetch(`/api/clubs/${activeClub.id}/players`, {
        credentials: "include",
      });

      if (!response.ok) {
        throw new Error("Fehler beim Laden der Player");
      }

      const data: Player[] = await response.json();
      setPlayers(data);
    } catch (error) {
      console.error("Error fetching players:", error);
      toast.error("Fehler beim Laden der Player");
      setPlayers([]);
    } finally {
      setIsLoading(false);
    }
  }, [activeClub]);

  const fetchRoles = React.useCallback(async () => {
    if (!activeClub) return;

    try {
      const response = await fetch(`/api/clubs/${activeClub.id}/roles`, {
        credentials: "include",
      });

      if (!response.ok) {
        if (response.status === 403) {
          setRoles([]);
          setRolesForbidden(true);
          return;
        }
        throw new Error("Fehler beim Laden der Rollen");
      }

      const data: Role[] = await response.json();
      setRoles(data);
    } catch (error) {
      console.error("Error fetching roles:", error);
      setRoles([]);
    } finally {
      setIsRolesLoading(false);
    }
  }, [activeClub]);

  const fetchOwnPlayer = React.useCallback(async () => {
    if (!activeClub) return;
    try {
      const response = await fetch(`/api/clubs/${activeClub.id}/players/me`, {
        credentials: "include",
      });
      setHasOwnPlayer(response.status !== 404);
    } catch {
      setHasOwnPlayer(true);
    }
  }, [activeClub]);

  useOnChange([activeClub], () => {
    if (!activeClub) return;
    setIsLoading(true);
    setIsRolesLoading(true);
    setRolesForbidden(false);
  });

  useLoad(loadPlayers);
  useLoad(fetchRoles);
  useLoad(fetchOwnPlayer);

  const fetchPlayers = () => {
    setIsLoading(true);
    return loadPlayers();
  };

  const handleCreate = (linkMe = false) => {
    setSelectedPlayer(null);
    setLinkMePreset(linkMe);
    setIsDialogOpen(true);
  };

  const handleEdit = (player: Player) => {
    setSelectedPlayer(player);
    setIsDialogOpen(true);
  };

  // Aus der Ersteinrichtung: ?neu=1 öffnet „Spieler anlegen“, ?neu=ich mit
  // „Das bin ich“, ?einladen=1 den ersten noch nicht verknüpften Spieler.
  const ready = !!activeClub && !isLoading && !isRolesLoading;
  useOpenFromQuery("neu", (value) => handleCreate(value === "ich"), ready);
  useOpenFromQuery(
    "einladen",
    () => {
      const uninvited = players.find((p) => !p.user_id);
      if (uninvited) {
        handleEdit(uninvited);
      } else {
        toast.info("Legen Sie zuerst den Spieler an, den Sie einladen möchten. Danach können Sie ihn einladen.");
        setInviteAfterCreate(true);
        handleCreate();
      }
    },
    ready,
  );

  const handleView = (player: Player) => {
    navigate(`/app/players/${player.id}`);
  };

  const handleDelete = (player: Player) => {
    setPlayerToDelete(player);
    setIsDeleteDialogOpen(true);
  };

  const handleSuccess = (created?: Player) => {
    fetchPlayers();
    fetchOwnPlayer();
    if (inviteAfterCreate && created && !created.user_id) {
      setPlayerToInvite(created);
    }
    setInviteAfterCreate(false);
  };

  // Opens the edit dialog (with the invitation) once the create dialog closed.
  useOnChange([playerToInvite, isDialogOpen], () => {
    if (playerToInvite && !isDialogOpen) {
      setSelectedPlayer(playerToInvite);
      setPlayerToInvite(null);
      setIsDialogOpen(true);
    }
  });

  if (!activeClub) {
    return (
      <div className="flex flex-col items-center justify-center py-12">
        <p className="text-muted-foreground">
          Bitte wählen Sie einen Club aus, um die Spieler zu sehen.
        </p>
      </div>
    );
  }

  // Show empty state only if roles loaded successfully and list is empty (not on 403)
  if (!isRolesLoading && roles.length === 0 && !rolesForbidden) {
    return (
      <div className="flex flex-col items-center justify-center py-12 px-4">
        <Card className="max-w-md">
          <CardHeader className="text-center">
            <div className="mx-auto mb-4 flex size-12 items-center justify-center rounded-full bg-muted">
              <ShieldIcon className="size-6 text-muted-foreground" />
            </div>
            <CardTitle>Keine Rollen vorhanden</CardTitle>
            <CardDescription>
              Bevor Sie Spieler erstellen können, müssen Sie mindestens eine
              Rolle definieren. Rollen bestimmen die Berechtigungen und
              Eigenschaften der Spieler.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex justify-center">
            <Button onClick={() => navigate("/app/roles?neu=1")}>
              Erste Rolle erstellen
            </Button>
          </CardContent>
        </Card>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4 py-4 md:gap-6 md:py-6">
      <div className="px-4 lg:px-6">
        {rolesForbidden && (
          <p className="mb-4 text-sm text-muted-foreground">
            Rollen konnten nicht geladen werden. Die Zuweisung von Rollen im
            Spieler-Dialog ist eingeschränkt.
          </p>
        )}
        <PlayersDataTable
            players={players}
            roles={roles}
            onView={handleView}
            onEdit={handleEdit}
            onDelete={handleDelete}
            onCreate={() => handleCreate()}
            isLoading={isLoading}
            clubId={activeClub?.id}
            canCreate={canCreate("players")}
            canUpdate={canUpdate("players")}
            canDelete={canDelete("players")}
          />
        </div>

      <PlayerDialog
        open={isDialogOpen}
        onOpenChange={(open) => {
          setIsDialogOpen(open);
          if (!open) setInviteAfterCreate(false);
        }}
        player={selectedPlayer}
        clubId={activeClub.id}
        roles={roles}
        couplesModeEnabled={activeClub?.couples_mode_enabled ?? false}
        canChangeRole={canUpdate("roles")}
        offerLinkMe={!hasOwnPlayer}
        initialLinkMe={linkMePreset}
        onSuccess={handleSuccess}
      />

      <DeletePlayerDialog
        open={isDeleteDialogOpen}
        onOpenChange={setIsDeleteDialogOpen}
        player={playerToDelete}
        clubId={activeClub.id}
        onSuccess={handleSuccess}
      />
    </div>
  );
}

export default PlayersPage;

