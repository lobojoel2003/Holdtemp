// SPDX-License-Identifier: AGPL-3.0-or-later
// Strings, temperature and time formatting for English, Spanish and
// Simplified Chinese. Every device picks its own language and unit.

const en = {
  'nav.now': 'Now', 'nav.checks': 'Checks', 'nav.cooling': 'Cooling', 'nav.logs': 'Logs', 'nav.settings': 'Settings',
  'live': 'Live', 'offline': 'Can’t reach the hub — retrying…',
  'shift.label': 'On shift', 'shift.pick': 'Who’s on shift?', 'shift.none': 'Tap to choose', 'shift.typeInitials': 'Your initials',
  'state.ok': 'In range', 'state.pending': 'Out of range', 'state.alarm': 'Alarm', 'state.offline': 'No signal',
  'state.due': 'Check due', 'state.manual': 'Checked by hand', 'state.waiting': 'Waiting for sensor',
  'unit.limit': 'Limit', 'unit.updated': 'Updated {ago}', 'unit.lowBattery': 'Battery low', 'unit.humidity': '{n}% RH',
  'unit.lastCheck': 'Last check {temp} · {who} · {time}', 'unit.noCheck': 'No checks yet', 'unit.nextDue': 'Next check {time}',
  'unit.dueSince': 'Due since {time}', 'unit.pendingFor': 'Out of range {dur} — alarm after {delay}',
  'unit.logCheck': 'Log check', 'unit.none': 'No units yet. Add your coolers and hot-holding units in Settings → Units.',
  'unit.noData': 'No readings yet', 'unit.cooling': 'Cooling now',
  'alert.high': '{unit} is too warm', 'alert.low': '{unit} is too cold', 'alert.offline': '{unit}: no signal',
  'alert.battery': '{unit}: sensor battery low', 'alert.cooling': 'Cooling failed: {item}',
  'alert.since': 'since {time}', 'alert.peak': 'worst {temp}', 'alert.ack': 'Acknowledge', 'alert.acked': 'Handled by {who}',
  'alert.ackTitle': 'What did you do?', 'alert.note': 'Note (optional)',
  'ago.now': 'just now',
  'kind.cooler': 'Cooler', 'kind.freezer': 'Freezer', 'kind.hot_holding': 'Hot holding', 'kind.ambient': 'Dry storage', 'kind.other': 'Other',
  'check.hot_hold': 'Hot holding', 'check.cold_hold': 'Cold holding', 'check.reheat': 'Reheating', 'check.receiving': 'Receiving', 'check.other': 'Probe check',
  'action.reheat_restart': 'Reheated, cooling restarted', 'action.discard': 'Thrown out', 'action.reheat': 'Reheated',
  'action.moved': 'Moved to a working unit', 'action.thermostat': 'Adjusted thermostat / closed door', 'action.service': 'Called for service',
  'action.ice_bath': 'Ice bath / smaller pans', 'action.time_control': 'Moved to time as a control', 'action.rejected': 'Rejected delivery',
  'action.none': 'No action needed',
  'checks.title': 'Log a check', 'checks.what': 'What are you checking?', 'checks.units': 'Units', 'checks.food': 'Food',
  'checks.item': 'Food or item', 'checks.itemPh': 'e.g. Rice, well 3', 'checks.needs': 'Needs {limit}', 'checks.noLimit': 'No limit for this check',
  'checks.ok': 'OK', 'checks.fail': 'Out of range — {limit}', 'checks.action': 'What did you do?', 'checks.actionRequired': 'Pick what you did',
  'checks.save': 'Save', 'checks.saved': 'Saved: {item} {temp}', 'checks.today': 'Today', 'checks.none': 'Nothing logged today yet.',
  'checks.who': 'Who', 'checks.needItem': 'Say what you checked', 'checks.needTemp': 'Enter a temperature', 'checks.needStaff': 'Choose who is checking',
  'cooling.title': 'Cooling', 'cooling.start': 'Start cooling', 'cooling.active': 'In progress', 'cooling.recent': 'Last 3 days',
  'cooling.none': 'Nothing is cooling right now.', 'cooling.item': 'What are you cooling?', 'cooling.itemPh': 'e.g. Chili',
  'cooling.profile': 'Type', 'profile.cooked': 'Cooked food', 'profile.cookedHint': '{hot} → {mid} in 2 h, then → {cold} by 6 h',
  'profile.ambient': 'Room-temperature ingredients', 'profile.ambientHint': '→ {cold} within 4 h',
  'cooling.startTemp': 'Temperature now', 'cooling.probe': 'Probe sensor', 'cooling.noProbe': 'None — I’ll log by hand',
  'cooling.go': 'Start the clock', 'cooling.stage': 'Stage {n}', 'cooling.reach': 'Reach {target} by {time}', 'cooling.left': '{dur} left',
  'cooling.met': 'Reached at {time}', 'cooling.missed': 'Missed', 'cooling.last': 'Last {temp} at {time}', 'cooling.log': 'Log temperature',
  'cooling.failed1': 'Missed the 2-hour stage. Reheat to {reheat} and restart cooling, or throw it out.',
  'cooling.failed2': 'Missed the deadline. Throw it out.', 'cooling.reheat': 'Reheated — restart', 'cooling.discard': 'Thrown out',
  'cooling.passed': 'Cooled to {target} in {dur}', 'cooling.stop': 'Stop & throw out', 'cooling.confirmStop': 'Throw out the {item}?',
  'cooling.started': 'Started {time} at {temp} by {who}', 'cooling.chart': 'Temperature log', 'cooling.logged': 'Logged {temp}',
  'cooling.needItem': 'Say what you are cooling', 'cooling.tooCold': 'Already at or below {target}. Start the log while the food is still hotter than that.', 'cooling.restarted': 'Cooling restarted',
  'status.active': 'In progress', 'status.passed': 'Passed', 'status.failed': 'Failed', 'status.discarded': 'Thrown out',
  'logs.title': 'Inspection report', 'logs.hint': 'Opens a page laid out for printing. Use Print → Save as PDF to email it.',
  'logs.range': 'Dates', 'range.today': 'Today', 'range.yesterday': 'Yesterday', 'range.7': 'Last 7 days', 'range.30': 'Last 30 days',
  'range.custom': 'Custom', 'logs.from': 'From', 'logs.to': 'To', 'logs.lang': 'Report language', 'logs.print': 'Open printable report',
  'logs.csv': 'Raw data (CSV)', 'logs.readings': 'Sensor readings', 'logs.checks': 'Checks', 'logs.cooling': 'Cooling', 'logs.alerts': 'Alarms',
  'logs.alarmHistory': 'Alarms in this period', 'logs.noAlerts': 'No alarms in this period.', 'logs.ongoing': 'ongoing',
  'settings.device': 'This device', 'settings.language': 'Language', 'settings.unit': 'Temperature unit', 'settings.theme': 'Theme',
  'theme.auto': 'Automatic', 'theme.light': 'Light', 'theme.dark': 'Dark', 'settings.notify': 'Pop-up alerts on this device',
  'settings.notifyOn': 'Allow notifications', 'settings.notifyDenied': 'Notifications are blocked in this browser’s settings.',
  'settings.notifyGranted': 'Notifications are on.', 'settings.sound': 'Beep for reminders and alarms',
  'settings.kitchen': 'Kitchen', 'settings.name': 'Kitchen name', 'settings.hours': 'Open hours', 'settings.hoursHint': 'Reminders are sent only while open, e.g. 06:00-23:00',
  'settings.staff': 'Staff', 'settings.staffHint': 'Names or initials, separated by commas', 'settings.defaultLang': 'Language for reports and alerts',
  'settings.defaultUnit': 'Default temperature unit', 'settings.saved': 'Saved',
  'settings.units': 'Units', 'settings.addUnit': 'Add unit', 'settings.sensors': 'Sensors', 'settings.channels': 'Notification channels',
  'settings.noChannels': 'No channels yet. Add ntfy, SMS or webhook channels under notify: in holdtemp.yaml.',
  'settings.test': 'Send test', 'settings.testSent': 'Test sent', 'settings.about': 'About', 'settings.version': 'Version',
  'settings.database': 'Database', 'settings.ble': 'Bluetooth', 'settings.mqtt': 'MQTT', 'settings.timezone': 'Time zone',
  'settings.admin': 'Admin', 'settings.adminLogin': 'Enter admin PIN', 'settings.lock': 'Lock this device',
  'settings.adminOnly': 'Ask an admin to change this.', 'settings.on': 'On', 'settings.off': 'Off',
  'ble.scanning': 'Scanning', 'ble.error': 'Not available', 'ble.unsupported': 'Not on this system', 'ble.off': 'Off',
  'unitEdit.edit': 'Edit unit', 'unitEdit.new': 'New unit', 'unitEdit.name': 'Name', 'unitEdit.kind': 'Kind',
  'unitEdit.sensor': 'Sensor', 'unitEdit.noSensor': 'No sensor — checked by hand', 'unitEdit.min': 'Low limit',
  'unitEdit.max': 'High limit', 'unitEdit.none': 'none', 'unitEdit.delay': 'Alarm after out of range for',
  'unitEdit.checkEvery': 'Remind to check every', 'unitEdit.archive': 'Remove unit',
  'unitEdit.confirmArchive': 'Remove {name}? Its history stays in the reports.', 'unitEdit.limitsHint': 'Food Code: coolers ≤ {cold}, hot holding ≥ {hot}.',
  'sensor.label': 'Label', 'sensor.offset': 'Calibration offset', 'sensor.offsetHint': 'Added to every reading. Check sensors in an ice bath ({ice}).',
  'sensor.ignore': 'Ignore this sensor', 'sensor.unassigned': 'Not assigned', 'sensor.seen': 'Seen {ago}', 'sensor.edit': 'Edit sensor',
  'sensor.none': 'No sensors heard yet. Every supported sensor in range shows up here.',
  'pin.title': 'Enter the kitchen PIN', 'pin.adminTitle': 'Enter the admin PIN', 'pin.go': 'Unlock', 'pin.wrong': 'Wrong PIN. Try again.', 'pin.locked': 'Too many wrong PINs. Wait 5 minutes.',
  'detail.24h': '24 hours', 'detail.7d': '7 days', 'detail.table': 'Table', 'detail.chart': 'Chart', 'detail.alerts': 'Recent alarms',
  'detail.checks': 'Recent checks', 'detail.none': 'None.', 'chart.time': 'Time', 'chart.low': 'Low', 'chart.high': 'High', 'chart.avg': 'Average',
  'chart.limit': 'limit {temp}', 'chart.title': 'Temperature, {range}',
  'min': '{n} min', 'hours': '{n} h', 'off': 'Off',
  'save': 'Save', 'cancel': 'Cancel', 'close': 'Close', 'edit': 'Edit', 'add': 'Add', 'required': 'Required',
  'error.generic': 'Something went wrong.', 'error.offline': 'Can’t reach the hub.',
};

const es = {
  'nav.now': 'Ahora', 'nav.checks': 'Controles', 'nav.cooling': 'Enfriar', 'nav.logs': 'Registros', 'nav.settings': 'Ajustes',
  'live': 'En vivo', 'offline': 'Sin conexión con el equipo — reintentando…',
  'shift.label': 'En turno', 'shift.pick': '¿Quién está en turno?', 'shift.none': 'Toque para elegir', 'shift.typeInitials': 'Sus iniciales',
  'state.ok': 'En rango', 'state.pending': 'Fuera de rango', 'state.alarm': 'Alarma', 'state.offline': 'Sin señal',
  'state.due': 'Toca medir', 'state.manual': 'Control manual', 'state.waiting': 'Esperando sensor',
  'unit.limit': 'Límite', 'unit.updated': 'Actualizado {ago}', 'unit.lowBattery': 'Batería baja', 'unit.humidity': '{n}% HR',
  'unit.lastCheck': 'Última medición {temp} · {who} · {time}', 'unit.noCheck': 'Sin mediciones aún', 'unit.nextDue': 'Próxima medición {time}',
  'unit.dueSince': 'Pendiente desde las {time}', 'unit.pendingFor': 'Fuera de rango {dur} — alarma a los {delay}',
  'unit.logCheck': 'Anotar medición', 'unit.none': 'Aún no hay unidades. Agregue sus refrigeradores y mesas calientes en Ajustes → Unidades.',
  'unit.noData': 'Sin lecturas aún', 'unit.cooling': 'Enfriando ahora',
  'alert.high': '{unit} está muy caliente', 'alert.low': '{unit} está muy fría', 'alert.offline': '{unit}: sin señal',
  'alert.battery': '{unit}: batería baja del sensor', 'alert.cooling': 'Enfriamiento fallido: {item}',
  'alert.since': 'desde las {time}', 'alert.peak': 'peor {temp}', 'alert.ack': 'Atender', 'alert.acked': 'Atendida por {who}',
  'alert.ackTitle': '¿Qué hizo?', 'alert.note': 'Nota (opcional)',
  'ago.now': 'ahora',
  'kind.cooler': 'Refrigerador', 'kind.freezer': 'Congelador', 'kind.hot_holding': 'Mantenimiento en caliente', 'kind.ambient': 'Almacén seco', 'kind.other': 'Otro',
  'check.hot_hold': 'Caliente', 'check.cold_hold': 'Frío', 'check.reheat': 'Recalentado', 'check.receiving': 'Recepción', 'check.other': 'Medición',
  'action.reheat_restart': 'Recalentado, enfriamiento reiniciado', 'action.discard': 'Desechado', 'action.reheat': 'Recalentado',
  'action.moved': 'Pasado a otra unidad', 'action.thermostat': 'Termostato ajustado / puerta cerrada', 'action.service': 'Se llamó al técnico',
  'action.ice_bath': 'Baño de hielo / bandejas más pequeñas', 'action.time_control': 'Pasado a control por tiempo', 'action.rejected': 'Entrega rechazada',
  'action.none': 'No hizo falta',
  'checks.title': 'Anotar una medición', 'checks.what': '¿Qué está midiendo?', 'checks.units': 'Unidades', 'checks.food': 'Comida',
  'checks.item': 'Comida o producto', 'checks.itemPh': 'p. ej. Arroz, bandeja 3', 'checks.needs': 'Debe estar {limit}', 'checks.noLimit': 'Sin límite para esta medición',
  'checks.ok': 'Bien', 'checks.fail': 'Fuera de rango — {limit}', 'checks.action': '¿Qué hizo?', 'checks.actionRequired': 'Elija lo que hizo',
  'checks.save': 'Guardar', 'checks.saved': 'Guardado: {item} {temp}', 'checks.today': 'Hoy', 'checks.none': 'Nada anotado hoy.',
  'checks.who': 'Quién', 'checks.needItem': 'Indique qué midió', 'checks.needTemp': 'Escriba una temperatura', 'checks.needStaff': 'Elija quién mide',
  'cooling.title': 'Enfriamiento', 'cooling.start': 'Empezar a enfriar', 'cooling.active': 'En curso', 'cooling.recent': 'Últimos 3 días',
  'cooling.none': 'No hay nada enfriándose.', 'cooling.item': '¿Qué está enfriando?', 'cooling.itemPh': 'p. ej. Chili',
  'cooling.profile': 'Tipo', 'profile.cooked': 'Comida cocinada', 'profile.cookedHint': '{hot} → {mid} en 2 h, luego → {cold} antes de 6 h',
  'profile.ambient': 'Ingredientes a temperatura ambiente', 'profile.ambientHint': '→ {cold} en 4 h',
  'cooling.startTemp': 'Temperatura ahora', 'cooling.probe': 'Sensor de sonda', 'cooling.noProbe': 'Ninguno — lo anoto a mano',
  'cooling.go': 'Iniciar el reloj', 'cooling.stage': 'Etapa {n}', 'cooling.reach': 'Llegar a {target} antes de las {time}', 'cooling.left': 'quedan {dur}',
  'cooling.met': 'Lo logró a las {time}', 'cooling.missed': 'No se logró', 'cooling.last': 'Última {temp} a las {time}', 'cooling.log': 'Anotar temperatura',
  'cooling.failed1': 'No llegó en 2 horas. Recaliente a {reheat} y vuelva a enfriar, o deséchelo.',
  'cooling.failed2': 'Se pasó el plazo. Deséchelo.', 'cooling.reheat': 'Recalentado — reiniciar', 'cooling.discard': 'Desechado',
  'cooling.passed': 'Enfriado a {target} en {dur}', 'cooling.stop': 'Parar y desechar', 'cooling.confirmStop': '¿Desechar {item}?',
  'cooling.started': 'Empezó a las {time} a {temp} · {who}', 'cooling.chart': 'Registro de temperatura', 'cooling.logged': 'Anotado {temp}',
  'cooling.needItem': 'Indique qué está enfriando', 'cooling.tooCold': 'Ya está a {target} o menos. Empiece el registro cuando la comida aún esté más caliente.', 'cooling.restarted': 'Enfriamiento reiniciado',
  'status.active': 'En curso', 'status.passed': 'Aprobado', 'status.failed': 'Fallido', 'status.discarded': 'Desechado',
  'logs.title': 'Informe para inspección', 'logs.hint': 'Abre una página lista para imprimir. Use Imprimir → Guardar como PDF para enviarla.',
  'logs.range': 'Fechas', 'range.today': 'Hoy', 'range.yesterday': 'Ayer', 'range.7': 'Últimos 7 días', 'range.30': 'Últimos 30 días',
  'range.custom': 'Otras fechas', 'logs.from': 'Desde', 'logs.to': 'Hasta', 'logs.lang': 'Idioma del informe', 'logs.print': 'Abrir informe para imprimir',
  'logs.csv': 'Datos (CSV)', 'logs.readings': 'Lecturas de sensores', 'logs.checks': 'Mediciones', 'logs.cooling': 'Enfriamiento', 'logs.alerts': 'Alarmas',
  'logs.alarmHistory': 'Alarmas en este periodo', 'logs.noAlerts': 'Sin alarmas en este periodo.', 'logs.ongoing': 'en curso',
  'settings.device': 'Este equipo', 'settings.language': 'Idioma', 'settings.unit': 'Unidad de temperatura', 'settings.theme': 'Tema',
  'theme.auto': 'Automático', 'theme.light': 'Claro', 'theme.dark': 'Oscuro', 'settings.notify': 'Avisos en este equipo',
  'settings.notifyOn': 'Permitir notificaciones', 'settings.notifyDenied': 'Las notificaciones están bloqueadas en este navegador.',
  'settings.notifyGranted': 'Notificaciones activadas.', 'settings.sound': 'Pitido en recordatorios y alarmas',
  'settings.kitchen': 'Cocina', 'settings.name': 'Nombre de la cocina', 'settings.hours': 'Horario', 'settings.hoursHint': 'Los recordatorios solo se envían en horario, p. ej. 06:00-23:00',
  'settings.staff': 'Personal', 'settings.staffHint': 'Nombres o iniciales, separados por comas', 'settings.defaultLang': 'Idioma de informes y alertas',
  'settings.defaultUnit': 'Unidad de temperatura por defecto', 'settings.saved': 'Guardado',
  'settings.units': 'Unidades', 'settings.addUnit': 'Agregar unidad', 'settings.sensors': 'Sensores', 'settings.channels': 'Canales de aviso',
  'settings.noChannels': 'Aún no hay canales. Agregue ntfy, SMS o webhooks en notify: de holdtemp.yaml.',
  'settings.test': 'Enviar prueba', 'settings.testSent': 'Prueba enviada', 'settings.about': 'Acerca de', 'settings.version': 'Versión',
  'settings.database': 'Base de datos', 'settings.ble': 'Bluetooth', 'settings.mqtt': 'MQTT', 'settings.timezone': 'Zona horaria',
  'settings.admin': 'Administración', 'settings.adminLogin': 'Ingresar PIN de administrador', 'settings.lock': 'Bloquear este equipo',
  'settings.adminOnly': 'Pida a un administrador que lo cambie.', 'settings.on': 'Sí', 'settings.off': 'No',
  'ble.scanning': 'Buscando', 'ble.error': 'No disponible', 'ble.unsupported': 'No en este sistema', 'ble.off': 'Apagado',
  'unitEdit.edit': 'Editar unidad', 'unitEdit.new': 'Nueva unidad', 'unitEdit.name': 'Nombre', 'unitEdit.kind': 'Tipo',
  'unitEdit.sensor': 'Sensor', 'unitEdit.noSensor': 'Sin sensor — control manual', 'unitEdit.min': 'Límite bajo',
  'unitEdit.max': 'Límite alto', 'unitEdit.none': 'ninguno', 'unitEdit.delay': 'Alarma tras estar fuera de rango',
  'unitEdit.checkEvery': 'Recordar medir cada', 'unitEdit.archive': 'Quitar unidad',
  'unitEdit.confirmArchive': '¿Quitar {name}? Su historial sigue en los informes.', 'unitEdit.limitsHint': 'Código de Alimentos: refrigeradores ≤ {cold}, caliente ≥ {hot}.',
  'sensor.label': 'Etiqueta', 'sensor.offset': 'Corrección de calibración', 'sensor.offsetHint': 'Se suma a cada lectura. Verifique los sensores en baño de hielo ({ice}).',
  'sensor.ignore': 'Ignorar este sensor', 'sensor.unassigned': 'Sin asignar', 'sensor.seen': 'Visto {ago}', 'sensor.edit': 'Editar sensor',
  'sensor.none': 'Aún no se oye ningún sensor. Aquí aparece cada sensor compatible que esté cerca.',
  'pin.title': 'Ingrese el PIN de la cocina', 'pin.adminTitle': 'Ingrese el PIN de administrador', 'pin.go': 'Desbloquear', 'pin.wrong': 'PIN incorrecto. Intente de nuevo.', 'pin.locked': 'Demasiados intentos. Espere 5 minutos.',
  'detail.24h': '24 horas', 'detail.7d': '7 días', 'detail.table': 'Tabla', 'detail.chart': 'Gráfica', 'detail.alerts': 'Alarmas recientes',
  'detail.checks': 'Mediciones recientes', 'detail.none': 'Ninguna.', 'chart.time': 'Hora', 'chart.low': 'Mín.', 'chart.high': 'Máx.', 'chart.avg': 'Promedio',
  'chart.limit': 'límite {temp}', 'chart.title': 'Temperatura, {range}',
  'min': '{n} min', 'hours': '{n} h', 'off': 'No',
  'save': 'Guardar', 'cancel': 'Cancelar', 'close': 'Cerrar', 'edit': 'Editar', 'add': 'Agregar', 'required': 'Obligatorio',
  'error.generic': 'Algo salió mal.', 'error.offline': 'No hay conexión con el equipo.',
};

const zh = {
  'nav.now': '现在', 'nav.checks': '检查', 'nav.cooling': '冷却', 'nav.logs': '记录', 'nav.settings': '设置',
  'live': '实时', 'offline': '连不上主机，正在重试…',
  'shift.label': '当班', 'shift.pick': '谁在当班？', 'shift.none': '点此选择', 'shift.typeInitials': '你的名字缩写',
  'state.ok': '正常', 'state.pending': '超出范围', 'state.alarm': '报警', 'state.offline': '无信号',
  'state.due': '该检查了', 'state.manual': '人工检查', 'state.waiting': '等待传感器',
  'unit.limit': '限值', 'unit.updated': '{ago}更新', 'unit.lowBattery': '电量低', 'unit.humidity': '湿度{n}%',
  'unit.lastCheck': '上次检查 {temp} · {who} · {time}', 'unit.noCheck': '还没有检查记录', 'unit.nextDue': '下次检查 {time}',
  'unit.dueSince': '{time}起该检查', 'unit.pendingFor': '已超出范围{dur}，{delay}后报警',
  'unit.logCheck': '记录检查', 'unit.none': '还没有设备。请在 设置 → 设备 里添加冷藏柜和保温设备。',
  'unit.noData': '还没有读数', 'unit.cooling': '正在冷却',
  'alert.high': '{unit}温度过高', 'alert.low': '{unit}温度过低', 'alert.offline': '{unit}：无信号',
  'alert.battery': '{unit}：传感器电量低', 'alert.cooling': '冷却失败：{item}',
  'alert.since': '自{time}起', 'alert.peak': '最差{temp}', 'alert.ack': '处理', 'alert.acked': '{who}已处理',
  'alert.ackTitle': '你做了什么？', 'alert.note': '备注（可选）',
  'ago.now': '刚刚',
  'kind.cooler': '冷藏', 'kind.freezer': '冷冻', 'kind.hot_holding': '热保温', 'kind.ambient': '干货储藏', 'kind.other': '其他',
  'check.hot_hold': '热保温', 'check.cold_hold': '冷藏', 'check.reheat': '复热', 'check.receiving': '收货', 'check.other': '测温',
  'action.reheat_restart': '已复热并重新冷却', 'action.discard': '已丢弃', 'action.reheat': '已复热',
  'action.moved': '已移到正常设备', 'action.thermostat': '已调温控器／关好门', 'action.service': '已叫维修',
  'action.ice_bath': '冰浴／改用小盘', 'action.time_control': '改为时间控制', 'action.rejected': '已拒收',
  'action.none': '无需处理',
  'checks.title': '记录检查', 'checks.what': '检查什么？', 'checks.units': '设备', 'checks.food': '食物',
  'checks.item': '食物或物品', 'checks.itemPh': '例如：米饭，3号格', 'checks.needs': '要求{limit}', 'checks.noLimit': '此检查没有限值',
  'checks.ok': '合格', 'checks.fail': '超出范围（{limit}）', 'checks.action': '你做了什么？', 'checks.actionRequired': '请选择采取的措施',
  'checks.save': '保存', 'checks.saved': '已保存：{item} {temp}', 'checks.today': '今天', 'checks.none': '今天还没有记录。',
  'checks.who': '谁', 'checks.needItem': '请写明检查的东西', 'checks.needTemp': '请输入温度', 'checks.needStaff': '请选择检查人',
  'cooling.title': '冷却', 'cooling.start': '开始冷却', 'cooling.active': '进行中', 'cooling.recent': '最近3天',
  'cooling.none': '现在没有正在冷却的食物。', 'cooling.item': '冷却什么？', 'cooling.itemPh': '例如：辣豆汤',
  'cooling.profile': '类型', 'profile.cooked': '熟食', 'profile.cookedHint': '2小时内{hot}→{mid}，6小时内→{cold}',
  'profile.ambient': '常温原料', 'profile.ambientHint': '4小时内→{cold}',
  'cooling.startTemp': '现在的温度', 'cooling.probe': '探针传感器', 'cooling.noProbe': '不用，我手动记录',
  'cooling.go': '开始计时', 'cooling.stage': '第{n}阶段', 'cooling.reach': '{time}前降到{target}', 'cooling.left': '还剩{dur}',
  'cooling.met': '{time}达到', 'cooling.missed': '未达到', 'cooling.last': '最近 {temp}（{time}）', 'cooling.log': '记录温度',
  'cooling.failed1': '2小时阶段未达到。请复热到{reheat}后重新冷却，或者丢弃。',
  'cooling.failed2': '超过期限。请丢弃。', 'cooling.reheat': '已复热，重新开始', 'cooling.discard': '已丢弃',
  'cooling.passed': '{dur}内冷却到{target}', 'cooling.stop': '停止并丢弃', 'cooling.confirmStop': '丢弃{item}？',
  'cooling.started': '{time}开始，{temp}，{who}', 'cooling.chart': '温度记录', 'cooling.logged': '已记录{temp}',
  'cooling.needItem': '请写明冷却的食物', 'cooling.tooCold': '已经在{target}或以下了。请在食物温度还高于这个值时开始记录。', 'cooling.restarted': '已重新开始冷却',
  'status.active': '进行中', 'status.passed': '合格', 'status.failed': '不合格', 'status.discarded': '已丢弃',
  'logs.title': '检查报告', 'logs.hint': '打开适合打印的页面。用 打印 → 另存为PDF 可以发邮件。',
  'logs.range': '日期', 'range.today': '今天', 'range.yesterday': '昨天', 'range.7': '最近7天', 'range.30': '最近30天',
  'range.custom': '自选', 'logs.from': '从', 'logs.to': '到', 'logs.lang': '报告语言', 'logs.print': '打开打印版报告',
  'logs.csv': '原始数据（CSV）', 'logs.readings': '传感器读数', 'logs.checks': '检查', 'logs.cooling': '冷却', 'logs.alerts': '报警',
  'logs.alarmHistory': '期间的报警', 'logs.noAlerts': '这段时间没有报警。', 'logs.ongoing': '进行中',
  'settings.device': '本设备', 'settings.language': '语言', 'settings.unit': '温度单位', 'settings.theme': '外观',
  'theme.auto': '自动', 'theme.light': '浅色', 'theme.dark': '深色', 'settings.notify': '本设备弹出提醒',
  'settings.notifyOn': '允许通知', 'settings.notifyDenied': '浏览器设置中已阻止通知。',
  'settings.notifyGranted': '通知已开启。', 'settings.sound': '提醒和报警时发出提示音',
  'settings.kitchen': '厨房', 'settings.name': '厨房名称', 'settings.hours': '营业时间', 'settings.hoursHint': '只在营业时间内发提醒，例如 06:00-23:00',
  'settings.staff': '员工', 'settings.staffHint': '名字或缩写，用逗号分开', 'settings.defaultLang': '报告和提醒的语言',
  'settings.defaultUnit': '默认温度单位', 'settings.saved': '已保存',
  'settings.units': '设备', 'settings.addUnit': '添加设备', 'settings.sensors': '传感器', 'settings.channels': '通知渠道',
  'settings.noChannels': '还没有通知渠道。请在 holdtemp.yaml 的 notify: 下添加 ntfy、短信或 webhook。',
  'settings.test': '发送测试', 'settings.testSent': '测试已发送', 'settings.about': '关于', 'settings.version': '版本',
  'settings.database': '数据库', 'settings.ble': '蓝牙', 'settings.mqtt': 'MQTT', 'settings.timezone': '时区',
  'settings.admin': '管理', 'settings.adminLogin': '输入管理员PIN', 'settings.lock': '锁定本设备',
  'settings.adminOnly': '请让管理员修改。', 'settings.on': '开', 'settings.off': '关',
  'ble.scanning': '正在扫描', 'ble.error': '不可用', 'ble.unsupported': '此系统不支持', 'ble.off': '关闭',
  'unitEdit.edit': '编辑设备', 'unitEdit.new': '新设备', 'unitEdit.name': '名称', 'unitEdit.kind': '类型',
  'unitEdit.sensor': '传感器', 'unitEdit.noSensor': '无传感器（人工检查）', 'unitEdit.min': '下限',
  'unitEdit.max': '上限', 'unitEdit.none': '无', 'unitEdit.delay': '超出范围多久后报警',
  'unitEdit.checkEvery': '检查提醒间隔', 'unitEdit.archive': '移除设备',
  'unitEdit.confirmArchive': '移除{name}？它的历史记录仍会保留在报告中。', 'unitEdit.limitsHint': '食品法规：冷藏≤{cold}，热保温≥{hot}。',
  'sensor.label': '标签', 'sensor.offset': '校准偏差', 'sensor.offsetHint': '会加到每个读数上。请用冰水（{ice}）校准传感器。',
  'sensor.ignore': '忽略这个传感器', 'sensor.unassigned': '未分配', 'sensor.seen': '{ago}收到', 'sensor.edit': '编辑传感器',
  'sensor.none': '还没收到任何传感器。范围内所有支持的传感器都会显示在这里。',
  'pin.title': '输入厨房PIN', 'pin.adminTitle': '输入管理员PIN', 'pin.go': '解锁', 'pin.wrong': 'PIN不对，请再试一次。', 'pin.locked': '错误次数太多，请等5分钟。',
  'detail.24h': '24小时', 'detail.7d': '7天', 'detail.table': '表格', 'detail.chart': '图表', 'detail.alerts': '最近报警',
  'detail.checks': '最近检查', 'detail.none': '无。', 'chart.time': '时间', 'chart.low': '最低', 'chart.high': '最高', 'chart.avg': '平均',
  'chart.limit': '限值{temp}', 'chart.title': '温度，{range}',
  'min': '{n}分钟', 'hours': '{n}小时', 'off': '关',
  'save': '保存', 'cancel': '取消', 'close': '关闭', 'edit': '编辑', 'add': '添加', 'required': '必填',
  'error.generic': '出错了。', 'error.offline': '连不上主机。',
};

export const dictionaries = { en, es, zh };
export const LANGS = [['en', 'English'], ['es', 'Español'], ['zh', '中文']];
const LOCALE = { en: 'en-US', es: 'es-US', zh: 'zh-CN' };

// ---------- preferences (per device) ----------

let kitchenTZ;
let kitchenDefaults = { language: 'en', temp_unit: 'F' };

export function setKitchen(tz, settings) {
  kitchenTZ = undefined;
  try { if (tz) { new Intl.DateTimeFormat('en', { timeZone: tz }); kitchenTZ = tz; } } catch { /* unknown zone: use the device's */ }
  if (settings) kitchenDefaults = settings;
}

function browserLang() {
  for (const l of navigator.languages || [navigator.language || 'en']) {
    const s = l.slice(0, 2).toLowerCase();
    if (dictionaries[s]) return s;
  }
  return null;
}

export const prefs = {
  lang: () => localStorage.getItem('holdtemp.lang') || browserLang() || kitchenDefaults.language || 'en',
  unit: () => localStorage.getItem('holdtemp.unit') || kitchenDefaults.temp_unit || 'F',
  theme: () => localStorage.getItem('holdtemp.theme') || 'auto',
  sound: () => localStorage.getItem('holdtemp.sound') !== 'off',
  set(key, v) { localStorage.setItem('holdtemp.' + key, v); },
};

// ---------- strings ----------

export function t(key, args) {
  const lang = prefs.lang();
  let s = (dictionaries[lang] && dictionaries[lang][key]) ?? en[key] ?? key;
  if (args) for (const [k, v] of Object.entries(args)) s = s.split('{' + k + '}').join(v);
  return s;
}

// ---------- temperatures ----------

export const FtoC = (f) => (f - 32) * 5 / 9;
export const CtoF = (c) => c * 9 / 5 + 32;
export const toC = (v, u) => (u === 'F' ? FtoC(v) : v);
export const fromC = (c, u) => (u === 'F' ? CtoF(c) : c);

export function fmtTemp(c, { unit = prefs.unit(), digits = 1, suffix = true } = {}) {
  if (c == null || !Number.isFinite(c)) return '—';
  let v = Math.round(fromC(c, unit) * 10 ** digits) / 10 ** digits;
  if (Object.is(v, -0)) v = 0;
  let s = digits === 0 ? String(Math.round(v)) : v.toFixed(digits).replace(/\.0+$/, '');
  return suffix ? s + '°' + unit : s;
}

// The Food Code limits, in °C, converted from °F.
export const LIMITS = { cold: FtoC(41), hot: FtoC(135), stage1: FtoC(70), reheat: FtoC(165), ice: 0 };

// ---------- time ----------

function dtf(opts) {
  return new Intl.DateTimeFormat(LOCALE[prefs.lang()] || 'en-US', { timeZone: kitchenTZ, ...opts });
}

export function fmtClock(d) {
  if (!d) return '—';
  return dtf({ hour: 'numeric', minute: '2-digit', hour12: prefs.lang() === 'en' }).format(new Date(d));
}

export function fmtDate(d) {
  return dtf({ weekday: 'short', month: 'short', day: 'numeric' }).format(new Date(d));
}

export function fmtDateTime(d) {
  const date = new Date(d);
  const today = dtf({ year: 'numeric', month: '2-digit', day: '2-digit' });
  if (today.format(date) === today.format(new Date())) return fmtClock(date);
  return fmtDate(date) + ' ' + fmtClock(date);
}

export function fmtDur(ms) {
  let m = Math.round(Math.abs(ms) / 60000);
  const hh = Math.floor(m / 60);
  m %= 60;
  if (prefs.lang() === 'zh') {
    if (hh === 0) return m + '分钟';
    return m === 0 ? hh + '小时' : hh + '小时' + m + '分钟';
  }
  if (hh === 0) return m + ' min';
  return m === 0 ? hh + ' h' : hh + ' h ' + m + ' min';
}

export function fmtAgo(d) {
  const s = (Date.now() - new Date(d).getTime()) / 1000;
  if (s < 45) return t('ago.now');
  const rtf = new Intl.RelativeTimeFormat(LOCALE[prefs.lang()] || 'en-US', { numeric: 'auto', style: 'short' });
  if (s < 3600) return rtf.format(-Math.round(s / 60), 'minute');
  if (s < 86400) return rtf.format(-Math.round(s / 3600), 'hour');
  return rtf.format(-Math.round(s / 86400), 'day');
}

// Today's date (YYYY-MM-DD) in the kitchen's time zone, shifted by days.
export function kitchenDate(offsetDays = 0) {
  const d = new Date(Date.now() + offsetDays * 86400000);
  const p = Object.fromEntries(new Intl.DateTimeFormat('en-CA', { timeZone: kitchenTZ, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(d).map((x) => [x.type, x.value]));
  return `${p.year}-${p.month}-${p.day}`;
}

export function alertTitle(a, unitName, item) {
  return t('alert.' + a.kind, { unit: unitName || '', item: item || a.detail || '' });
}

// actionLabel translates a known corrective action and shows anything
// else as typed.
export function actionLabel(a) {
  if (!a) return '';
  return en['action.' + a] ? t('action.' + a) : a;
}

// tzOffset returns the kitchen time zone's offset from UTC at instant ms.
export function tzOffset(ms) {
  const p = Object.fromEntries(new Intl.DateTimeFormat('en-US', {
    timeZone: kitchenTZ, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
  }).formatToParts(new Date(ms)).map((x) => [x.type, x.value]));
  return Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour % 24, +p.minute, +p.second) - Math.floor(ms / 1000) * 1000;
}

// localTicks returns instants in [x0, x1] that fall on whole multiples of
// stepMs in the kitchen's wall-clock time (midnights, every 4 hours, …).
export function localTicks(x0, x1, stepMs) {
  const out = [];
  for (let w = Math.ceil((x0 + tzOffset(x0)) / stepMs) * stepMs; out.length < 400; w += stepMs) {
    const t = w - tzOffset(w - tzOffset(x0));
    if (t > x1) break;
    if (t >= x0) out.push(t);
  }
  return out;
}
