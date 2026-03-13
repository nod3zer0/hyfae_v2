import 'package:flutter/material.dart';

class ModuleDescriptor {
  const ModuleDescriptor({
    required this.id,
    required this.displayName,
    required this.description,
    required this.icon,
    required this.actions,
  });

  final String id;
  final String displayName;
  final String description;
  final IconData icon;
  final List<ModuleAction> actions;
}

class ModuleAction {
  const ModuleAction({
    required this.id,
    required this.label,
    required this.operation,
  });

  final String id;
  final String label;
  final String operation;
}
