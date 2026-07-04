/// OpenUDC2 listener

function ListenerUI(mode_create)
{
    let spacer1 = form.create_vspacer()

    let labelPortBind = form.create_label("Bind port:");
    let spinPortBind = form.create_spin();
    spinPortBind.setRange(1, 65535);
    spinPortBind.setValue(2222);
    spinPortBind.setEnabled(mode_create)

    let spacer2 = form.create_vspacer()

    let layout = form.create_gridlayout();
    layout.addWidget(spacer1,            0, 0, 1, 3);
    layout.addWidget(labelPortBind,      1, 0, 1, 1);
    layout.addWidget(spinPortBind,       1, 1, 1, 2);
    layout.addWidget(spacer2,            2, 0, 1, 3);

    let container = form.create_container();
    container.put("port_bind", spinPortBind);

    let panel = form.create_panel();
    panel.setLayout(layout);

    return {
        ui_panel: panel,
        ui_container: container,
        ui_height: 650,
        ui_width: 650
    }
}
