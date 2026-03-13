import 'package:frontend/src/module_host/module_descriptor.dart';

class ModuleRegistry {
  ModuleRegistry(List<ModuleDescriptor> modules)
    : _modules = List<ModuleDescriptor>.unmodifiable(modules);

  final List<ModuleDescriptor> _modules;

  List<ModuleDescriptor> get modules => _modules;
}
