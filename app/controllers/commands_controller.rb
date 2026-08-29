# Issues a signed command envelope for a device. This is the legitimate path:
# a scoped bearer token proves the caller is allowed to command this device
# class, and the envelope itself (signed with the device's own key) is what
# actually authorizes the device to act on it. The two checks are independent
# on purpose: a stolen bearer token alone cannot forge a device signature, and
# a forged envelope alone cannot pass without a valid scope.
class CommandsController < ApplicationController
  def create
    require_scope!("device:command")
    device = Device.find_by!(external_id: params.require(:device_id))
    command = params.require(:command)

    envelope = device.build_envelope!(command: command)
    AuditLog.create!(
      application: current_token.application, device: device, action: "command_issued",
      scope_used: "device:command", command: command, counter: envelope[:counter], accepted: true
    )
    render json: envelope, status: :created
  end
end
