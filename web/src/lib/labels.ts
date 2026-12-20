// Inson o'qiy oladigan nomlar (server qaytaradigan kodlar uchun).

export const ALERT_LABEL: Record<string, string> = {
  removed: "Komponent olib tashlandi",
  added: "Yangi komponent qo'shildi",
  replaced: "Komponent almashtirildi",
  helper_killed: "Helper to'xtatildi",
  guardian_down: "Guardian ishlamayapti",
  collector_stopped: "Collector to'xtatildi",
  binary_missing: "Agent fayli o'chirilgan",
  config_restored: "Sozlama buzilgan (tiklandi)",
  bad_command_signature: "Soxta buyruq (imzo xato)",
  failed: "Yangilanish o'rnatilmadi",
  rolled_back: "Yangilanish qaytarildi (rollback)",
};

export const CATEGORY_LABEL: Record<string, string> = {
  hardware: "Hardware o'zgarishi",
  tamper: "Himoya buzilishi",
  update: "Yangilanish",
};

/** Hardware komponent turlari (hardware_components.kind) */
export const COMPONENT_LABEL: Record<string, string> = {
  cpu: "Protsessor", motherboard: "Ona plata", ram: "Operativ xotira", disk: "Disk", gpu: "Videokarta", nic: "Tarmoq kartasi",
};

export const OS_LABEL: Record<string, string> = { windows: "Windows", linux: "Linux", macos: "macOS" };
