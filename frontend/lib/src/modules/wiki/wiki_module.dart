import 'package:flutter/material.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';

ModuleDescriptor createWikiModule() {
  return const ModuleDescriptor(
    id: 'wiki',
    displayName: 'Wiki',
    description: 'Distributed notes/wiki layer synchronized by backend.',
    icon: Icons.menu_book,
    actions: <ModuleAction>[
      ModuleAction(
        id: 'wiki.page.search',
        label: 'Search page',
        operation: BackendEndpoints.wikiSearch,
      ),
      ModuleAction(
        id: 'wiki.page.create',
        label: 'Create page',
        operation: BackendEndpoints.wikiCreate,
      ),
      ModuleAction(
        id: 'wiki.page.edit',
        label: 'Edit page',
        operation: BackendEndpoints.wikiEdit,
      ),
      ModuleAction(
        id: 'wiki.page.history',
        label: 'Page history',
        operation: BackendEndpoints.wikiHistory,
      ),
    ],
  );
}
