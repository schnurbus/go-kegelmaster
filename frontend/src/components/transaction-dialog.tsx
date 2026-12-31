import * as React from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { Checkbox } from "@/components/ui/checkbox";
import { AlertTriangleIcon, GiftIcon, InfoIcon } from "lucide-react";

import type { CreateTransactionRequest } from "@/types/transaction";
import type { Player } from "@/types/player";
import { euroToCents, formatCentsToEuro, formatMoneyInput } from "@/types/player";
import { csrfTokenFromCookie } from "@/lib/csrf";
import { useOnChange } from "@/hooks/use-on-change";
import { useLoad } from "@/hooks/use-load";

type TransactionDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  clubId: string;
  onSuccess: () => void;
};

export function TransactionDialog({
  open,
  onOpenChange,
  clubId,
  onSuccess,
}: TransactionDialogProps) {
  const [isSubmitting, setIsSubmitting] = React.useState(false);
  const [players, setPlayers] = React.useState<Player[]>([]);
  const [isLoadingPlayers, setIsLoadingPlayers] = React.useState(false);
  const [autoTipEnabled, setAutoTipEnabled] = React.useState(true);
  const [couplesModeEnabled, setCouplesModeEnabled] = React.useState(false);
  // Per-deposit opt-out: lets a single deposit skip the club's auto-tip.
  const [applyAutoTip, setApplyAutoTip] = React.useState(true);
  const [clubBalance, setClubBalance] = React.useState<number>(0);

  const [transactionType, setTransactionType] = React.useState<
    "deposit" | "tip" | "expense"
  >("deposit");
  const [playerId, setPlayerId] = React.useState<string>("");
  const [playerIds, setPlayerIds] = React.useState<string[]>([]);
  const [amount, setAmount] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [transactionDate, setTransactionDate] = React.useState<string>(() => {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  });

  const fetchPlayers = React.useCallback(async () => {
    try {
      const response = await fetch(`/api/clubs/${clubId}/players`, {
        credentials: "include",
      });

      if (!response.ok) {
        throw new Error("Fehler beim Laden der Spieler");
      }

      const data: Player[] = await response.json();
      const sorted = [...data].sort((a, b) => a.name.localeCompare(b.name, "de"));
      setPlayers(sorted);
    } catch (error) {
      console.error("Error fetching players:", error);
      toast.error("Fehler beim Laden der Spieler");
    } finally {
      setIsLoadingPlayers(false);
    }
  }, [clubId]);

  const fetchClubInfo = React.useCallback(async () => {
    try {
      const response = await fetch(`/api/clubs/${clubId}`, {
        credentials: "include",
      });

      if (!response.ok) {
        throw new Error("Fehler beim Laden der Club-Informationen");
      }

      const data = await response.json();
      setAutoTipEnabled(data.auto_tip_enabled ?? true);
      setCouplesModeEnabled(data.couples_mode_enabled ?? false);
      setClubBalance(data.balance ?? 0);
    } catch (error) {
      console.error("Error fetching club info:", error);
      // Default to true if we can't fetch
      setAutoTipEnabled(true);
      setClubBalance(0);
    }
  }, [clubId]);

  // Fetch players and club info when dialog opens
  useOnChange([open, clubId], () => {
    if (open) setIsLoadingPlayers(true);
  });

  useLoad(open ? fetchPlayers : null);
  useLoad(open ? fetchClubInfo : null);

  // Reset form when dialog opens/closes
  useOnChange([open], () => {
    if (open) {
      const d = new Date();
      const today = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      setTransactionType("deposit");
      setPlayerId("");
      setPlayerIds([]);
      setAmount("");
      setDescription("");
      setTransactionDate(today);
      setApplyAutoTip(true);
    }
  });

  // Calculate auto-tip preview
  const getAutoTipPreview = () => {
    if (
      transactionType !== "deposit" ||
      !playerId ||
      !amount ||
      !autoTipEnabled ||
      !applyAutoTip
    ) {
      return null;
    }

    const player = players.find((p) => p.id === playerId);
    if (!player) return null;

    const amountCents = euroToCents(parseFloat(amount) || 0);
    const playerBalance = player.balance;

    // Player balance is negative (debt), deposit is positive
    if (playerBalance >= 0) {
      // Player has no debt, entire deposit becomes tip
      return {
        depositAmount: 0,
        tipAmount: amountCents,
        newBalance: 0,
      };
    }

    const debt = Math.abs(playerBalance);
    
    if (amountCents <= debt) {
      // Deposit doesn't cover full debt, no auto-tip
      return null;
    }

    // Deposit covers debt with excess
    const depositToBalance = debt;
    const autoTip = amountCents - debt;

    return {
      depositAmount: depositToBalance,
      tipAmount: autoTip,
      newBalance: 0,
    };
  };

  const autoTipPreview = getAutoTipPreview();
  const selectedPlayer = players.find((p) => p.id === playerId);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!amount || parseFloat(amount) <= 0) {
      toast.error("Betrag muss größer als 0 sein");
      return;
    }

    const useCouplesMode =
      transactionType === "deposit" && couplesModeEnabled && playerIds.length >= 2;
    const singleFromCouplesList =
      transactionType === "deposit" &&
      couplesModeEnabled &&
      playerIds.length === 1;
    if (transactionType === "deposit" || transactionType === "tip") {
      if (useCouplesMode || singleFromCouplesList) {
        // Paar-Modus: 2+ or 1 from list (single deposit)
      } else if (!playerId) {
        toast.error(
          couplesModeEnabled && transactionType === "deposit"
            ? "Bitte mindestens einen Spieler auswählen (oder zwei für gemeinsame Einzahlung)"
            : "Bitte wählen Sie einen Spieler aus"
        );
        return;
      }
    }

    setIsSubmitting(true);

    try {
      const body: CreateTransactionRequest = {
        transaction_type: transactionType,
        amount: euroToCents(parseFloat(amount)),
        description: description.trim(),
        transaction_date: transactionDate,
      };
      if (transactionType === "deposit" && autoTipEnabled && !applyAutoTip) {
        body.skip_auto_tip = true;
      }
      if (useCouplesMode) {
        body.player_ids = playerIds;
      } else {
        body.player_id =
          (couplesModeEnabled && transactionType === "deposit" && playerIds.length === 1
            ? playerIds[0]
            : playerId) || undefined;
      }

      const response = await fetch(`/api/clubs/${clubId}/transactions`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token":
            csrfTokenFromCookie(),
        },
        credentials: "include",
        body: JSON.stringify(body),
      });

      if (!response.ok) {
        const errorData = await response.json().catch(() => ({}));
        throw new Error(errorData.message || "Fehler beim Erstellen der Transaktion");
      }

      const successMessage = autoTipPreview
        ? `Transaktion erstellt: ${formatCentsToEuro(autoTipPreview.depositAmount)} Einzahlung + ${formatCentsToEuro(autoTipPreview.tipAmount)} Auto-Tip`
        : "Transaktion erfolgreich erstellt";

      toast.success(successMessage);
      onSuccess();
      onOpenChange(false);
    } catch (error) {
      console.error("Error creating transaction:", error);
      toast.error(
        error instanceof Error ? error.message : "Fehler beim Erstellen der Transaktion"
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  const getDefaultDescription = () => {
    switch (transactionType) {
      case "deposit":
        return "Einzahlung";
      case "tip":
        return "Trinkgeld";
      case "expense":
        return "Ausgabe";
      default:
        return "";
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90dvh] flex-col sm:max-w-[500px]">
        <DialogHeader className="shrink-0">
          <DialogTitle>Transaktion erstellen</DialogTitle>
          <DialogDescription>
            Erstellen Sie eine manuelle Transaktion (Einzahlung, Trinkgeld oder Ausgabe).
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 space-y-4 overflow-y-auto">
          <div className="space-y-2">
            <Label htmlFor="transaction_type">
              Transaktionstyp <span className="text-red-500">*</span>
            </Label>
            <Select
              value={transactionType}
              onValueChange={(value: "deposit" | "tip" | "expense") => {
                setTransactionType(value);
                setPlayerId("");
                setPlayerIds([]);
              }}
              required
            >
              <SelectTrigger id="transaction_type">
                <SelectValue placeholder="Typ auswählen" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="deposit">Einzahlung</SelectItem>
                <SelectItem value="tip">Trinkgeld</SelectItem>
                <SelectItem value="expense">Ausgabe</SelectItem>
              </SelectContent>
            </Select>
            <p className="text-sm text-muted-foreground">
              Grundgebühren und Strafgebühren werden automatisch erstellt
            </p>
          </div>

          <div className="space-y-2">
            <Label htmlFor="transaction_date">
              Transaktionsdatum <span className="text-red-500">*</span>
            </Label>
            <Input
              id="transaction_date"
              type="date"
              value={transactionDate}
              onChange={(e) => setTransactionDate(e.target.value)}
              required
            />
          </div>

          {(transactionType === "deposit" || transactionType === "tip") && (
            <div className="space-y-2">
              {transactionType === "deposit" && couplesModeEnabled ? (
                <>
                  <Label>
                    Spieler (Paar-Modus) <span className="text-red-500">*</span>
                  </Label>
                  <p className="text-sm text-muted-foreground">
                    Mindestens 2 Spieler für gemeinsame Einzahlung auswählen. Der Betrag wird
                    gleichmäßig verteilt.
                  </p>
                  <div className="border rounded-md p-3 space-y-2 max-h-48 overflow-y-auto">
                    {players.map((player) => (
                      <div
                        key={player.id}
                        className="flex items-center space-x-2"
                      >
                        <Checkbox
                          id={`player-${player.id}`}
                          checked={playerIds.includes(player.id)}
                          onCheckedChange={(checked) => {
                            if (checked) {
                              setPlayerIds((prev) => [...prev, player.id]);
                              setPlayerId("");
                            } else {
                              setPlayerIds((prev) =>
                                prev.filter((id) => id !== player.id)
                              );
                            }
                          }}
                        />
                        <Label
                          htmlFor={`player-${player.id}`}
                          className="text-sm font-normal cursor-pointer flex-1"
                        >
                          {player.name} – Balance:{" "}
                          {formatCentsToEuro(player.balance)}
                        </Label>
                      </div>
                    ))}
                  </div>
                  {playerIds.length === 1 && (
                    <p className="text-sm text-muted-foreground">
                      Ein Spieler: normale Einzahlung. Zwei oder mehr: Betrag
                      wird gleichmäßig verteilt (Paar-Modus).
                    </p>
                  )}
                </>
              ) : (
                <>
                  <Label htmlFor="player_id">
                    Spieler <span className="text-red-500">*</span>
                  </Label>
                  <Select
                    value={playerId}
                    onValueChange={(v) => {
                      setPlayerId(v);
                      setPlayerIds([]);
                    }}
                    required={!couplesModeEnabled || playerIds.length < 2}
                    disabled={isLoadingPlayers}
                  >
                    <SelectTrigger id="player_id">
                      <SelectValue placeholder="Spieler auswählen" />
                    </SelectTrigger>
                    <SelectContent>
                      {players.map((player) => (
                        <SelectItem key={player.id} value={player.id}>
                          {player.name} - Balance:{" "}
                          {formatCentsToEuro(player.balance)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {selectedPlayer && (
                    <p className="text-sm text-muted-foreground">
                      Aktuelles Guthaben:{" "}
                      <span
                        className={
                          selectedPlayer.balance < 0
                            ? "text-red-500 font-medium"
                            : selectedPlayer.balance > 0
                              ? "text-green-500 font-medium"
                              : ""
                        }
                      >
                        {formatCentsToEuro(selectedPlayer.balance)}
                      </span>
                      {selectedPlayer.balance < 0 && (
                        <span>
                          {" "}
                          (Schulden:{" "}
                          {formatCentsToEuro(
                            Math.abs(selectedPlayer.balance)
                          )}
                          )
                        </span>
                      )}
                    </p>
                  )}
                </>
              )}
            </div>
          )}

          <div className="space-y-2">
            <Label htmlFor="amount">
              Betrag (€) <span className="text-red-500">*</span>
            </Label>
            <Input
              id="amount"
              type="number"
              step="0.01"
              min="0.01"
              placeholder="10.00"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              onBlur={() => setAmount(formatMoneyInput(amount))}
              required
            />
            {transactionType === "expense" && amount && parseFloat(amount) > 0 && (
              <div className="space-y-2">
                <p className="text-sm text-muted-foreground">
                  Club-Guthaben: {formatCentsToEuro(clubBalance)}
                </p>
                {euroToCents(parseFloat(amount)) > clubBalance && (
                  <div className="flex items-start gap-2 p-3 rounded-md bg-yellow-50 dark:bg-yellow-950 border border-yellow-200 dark:border-yellow-800">
                    <span className="mt-0.5" title="Warnung">
                      <AlertTriangleIcon className="size-4 text-yellow-600 dark:text-yellow-500" />
                    </span>
                    <p className="text-sm text-yellow-800 dark:text-yellow-200">
                      <strong>Warnung:</strong> Diese Ausgabe würde das Club-Guthaben auf{" "}
                      {formatCentsToEuro(clubBalance - euroToCents(parseFloat(amount)))} reduzieren.
                    </p>
                  </div>
                )}
              </div>
            )}
          </div>

          {/* Auto-Tip Preview */}
          {autoTipPreview && (
            <div className="rounded-md border border-blue-500 bg-blue-50 dark:bg-blue-950 p-4">
              <div className="flex items-start gap-3">
                <GiftIcon className="size-5 text-blue-500 mt-0.5" />
                <div className="flex-1">
                  <div className="font-medium text-blue-700 dark:text-blue-300">
                    Auto-Tip Vorschau
                  </div>
                  <div className="mt-2 space-y-1 text-sm text-blue-600 dark:text-blue-400">
                    <div>
                      Einzahlung: {formatCentsToEuro(autoTipPreview.depositAmount)} →
                      Balance wird auf €0,00 gesetzt
                    </div>
                    <div className="font-medium">
                      Auto-Tip: {formatCentsToEuro(autoTipPreview.tipAmount)} → Club
                      erhält Trinkgeld
                    </div>
                  </div>
                </div>
              </div>
            </div>
          )}

          <div className="space-y-2">
            <Label htmlFor="description">Beschreibung (optional)</Label>
            <Textarea
              id="description"
              placeholder={getDefaultDescription()}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={3}
            />
          </div>

          {transactionType === "deposit" && autoTipEnabled && (
            <div className="rounded-md border bg-muted p-3 space-y-3">
              <div className="flex items-start gap-2">
                <InfoIcon className="size-4 mt-0.5" />
                <p className="text-sm text-muted-foreground">
                  {applyAutoTip
                    ? "Auto-Tip ist für diesen Club aktiviert. Überschüssige Einzahlungen werden automatisch als Trinkgeld verbucht."
                    : "Auto-Tip ist für diese Einzahlung deaktiviert. Der volle Betrag wird als Einzahlung gebucht, ein Überschuss bleibt als Guthaben beim Spieler."}
                </p>
              </div>
              <div className="flex items-center space-x-2">
                <Checkbox
                  id="apply_auto_tip"
                  checked={applyAutoTip}
                  onCheckedChange={(checked) => setApplyAutoTip(checked === true)}
                />
                <Label
                  htmlFor="apply_auto_tip"
                  className="text-sm font-normal cursor-pointer"
                >
                  Auto-Tip für diese Einzahlung anwenden
                </Label>
              </div>
            </div>
          )}

          </div>
          <DialogFooter className="shrink-0 gap-2 pt-4">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={isSubmitting}
            >
              Abbrechen
            </Button>
            <Button type="submit" disabled={isSubmitting}>
              {isSubmitting ? "Erstelle..." : "Erstellen"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
