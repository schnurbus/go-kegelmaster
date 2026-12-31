import * as React from "react";
import { toast } from "sonner";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";

import type { Player } from "@/types/player";
import { csrfTokenFromCookie } from "@/lib/csrf";

type DeletePlayerDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  player: Player | null;
  clubId: string;
  onSuccess: () => void;
};

export function DeletePlayerDialog({
  open,
  onOpenChange,
  player,
  clubId,
  onSuccess,
}: DeletePlayerDialogProps) {
  const [isDeleting, setIsDeleting] = React.useState(false);

  const handleDelete = async () => {
    if (!player) return;

    setIsDeleting(true);

    try {
      const response = await fetch(
        `/api/clubs/${clubId}/players/${player.id}`,
        {
          method: "DELETE",
          headers: {
            "X-CSRF-Token": csrfTokenFromCookie(),
          },
          credentials: "include",
        }
      );

      if (!response.ok) {
        const errorData = await response.json().catch(() => ({}));
        throw new Error(errorData.message || "Fehler beim Löschen");
      }

      toast.success("Player erfolgreich gelöscht");
      onSuccess();
      onOpenChange(false);
    } catch (error) {
      console.error("Error deleting player:", error);
      toast.error(
        error instanceof Error ? error.message : "Fehler beim Löschen"
      );
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Player wirklich löschen?</AlertDialogTitle>
          <AlertDialogDescription>
            Möchten Sie den Player "{player?.name}" wirklich löschen? Diese
            Aktion kann nicht rückgängig gemacht werden. Hat der Player bereits
            Buchungen, lässt er sich nicht löschen. Setzen Sie ihn dann beim
            Bearbeiten auf „Inaktiv“.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={isDeleting}>
            Abbrechen
          </AlertDialogCancel>
          <AlertDialogAction
            onClick={handleDelete}
            disabled={isDeleting}
            className="bg-red-600 hover:bg-red-700"
          >
            {isDeleting ? "Lösche..." : "Löschen"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

