/*eslint-disable block-scoped-var, id-length, no-control-regex, no-magic-numbers, no-mixed-operators, no-prototype-builtins, no-redeclare, no-shadow, no-var, sort-vars, default-case, jsdoc/require-param*/
(function(global, factory) { /* global define, require, module */

    /* AMD */ if (typeof define === 'function' && define.amd)
        define(["protobufjs/minimal"], factory);

    /* CommonJS */ else if (typeof require === 'function' && typeof module === 'object' && module && module.exports)
        module.exports = factory(require("protobufjs/minimal"));

})(this, function($protobuf) {
    "use strict";

    // Common aliases
    var $Reader = $protobuf.Reader, $Writer = $protobuf.Writer, $util = $protobuf.util;
    var $Object = $util.global.Object, $undefined = $util.global.undefined, $Error = $util.global.Error, $RangeError = $util.global.RangeError;
    
    // Exported root namespace
    var $root = $protobuf.roots["default"] || ($protobuf.roots["default"] = {});
    
    $root.drift = (function() {
    
        /**
         * Namespace drift.
         * @exports drift
         * @namespace
         */
        var drift = {};
    
        drift.RoomLine = (function() {
    
            /**
             * Properties of a RoomLine.
             * @typedef {Object} drift.RoomLine.$Properties
             * @property {number|Long|null} [id] RoomLine id
             * @property {number|Long|null} [roomId] RoomLine roomId
             * @property {number|Long|null} [senderId] RoomLine senderId
             * @property {string|null} [name] RoomLine name
             * @property {string|null} [content] RoomLine content
             * @property {boolean|null} [filtered] RoomLine filtered
             * @property {string|null} [call] RoomLine call
             * @property {Array.<Uint8Array>} [$unknowns] Unknown fields preserved while decoding when enabled
             */
    
            /**
             * Properties of a RoomLine.
             * @memberof drift
             * @interface IRoomLine
             * @augments drift.RoomLine.$Properties
             * @deprecated Use drift.RoomLine.$Properties instead.
             */
    
            /**
             * Shape of a RoomLine.
             * @typedef {drift.RoomLine.$Properties} drift.RoomLine.$Shape
             */
    
            /**
             * Constructs a new RoomLine.
             * @memberof drift
             * @classdesc Represents a RoomLine.
             * @constructor
             * @param {drift.RoomLine.$Properties=} [properties] Properties to set
             * @property {Array.<Uint8Array>} [$unknowns] Unknown fields preserved while decoding when enabled
             */
            var RoomLine = function (properties) {
                if (properties)
                    for (var keys = $Object.keys(properties), i = 0; i < keys.length; ++i)
                        if (properties[keys[i]] != null && keys[i] !== "__proto__")
                            this[keys[i]] = properties[keys[i]];
            };
    
            /**
             * RoomLine id.
             * @member {number|Long} id
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.id = $util.Long ? $util.Long.fromBits(0,0,true) : 0;
    
            /**
             * RoomLine roomId.
             * @member {number|Long} roomId
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.roomId = $util.Long ? $util.Long.fromBits(0,0,true) : 0;
    
            /**
             * RoomLine senderId.
             * @member {number|Long} senderId
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.senderId = $util.Long ? $util.Long.fromBits(0,0,true) : 0;
    
            /**
             * RoomLine name.
             * @member {string} name
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.name = "";
    
            /**
             * RoomLine content.
             * @member {string} content
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.content = "";
    
            /**
             * RoomLine filtered.
             * @member {boolean} filtered
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.filtered = false;
    
            /**
             * RoomLine call.
             * @member {string} call
             * @memberof drift.RoomLine
             * @instance
             */
            RoomLine.prototype.call = "";
    
            /**
             * Encodes the specified RoomLine message. Does not implicitly {@link drift.RoomLine.verify|verify} messages.
             * @function encode
             * @memberof drift.RoomLine
             * @static
             * @param {drift.RoomLine.$Properties} message RoomLine message or plain object to encode
             * @param {$protobuf.Writer} [writer] Writer to encode to
             * @returns {$protobuf.Writer} Writer
             */
            RoomLine.encode = function (message, writer, _depth) {
                if (!writer)
                    writer = $Writer.create();
                if (_depth === $undefined)
                    _depth = 0;
                if (_depth > $util.recursionLimit)
                    throw $Error("max depth exceeded");
                if (message.id != null && $Object.hasOwnProperty.call(message, "id") && (typeof message.id === "object" ? message.id.low || message.id.high : message.id !== 0))
                    writer.uint32(/* id 1, wireType 0 =*/8).uint64(message.id);
                if (message.roomId != null && $Object.hasOwnProperty.call(message, "roomId") && (typeof message.roomId === "object" ? message.roomId.low || message.roomId.high : message.roomId !== 0))
                    writer.uint32(/* id 2, wireType 0 =*/16).uint64(message.roomId);
                if (message.senderId != null && $Object.hasOwnProperty.call(message, "senderId") && (typeof message.senderId === "object" ? message.senderId.low || message.senderId.high : message.senderId !== 0))
                    writer.uint32(/* id 3, wireType 0 =*/24).uint64(message.senderId);
                if (message.name != null && $Object.hasOwnProperty.call(message, "name") && message.name !== "")
                    writer.uint32(/* id 4, wireType 2 =*/34).string(message.name);
                if (message.content != null && $Object.hasOwnProperty.call(message, "content") && message.content !== "")
                    writer.uint32(/* id 5, wireType 2 =*/42).string(message.content);
                if (message.filtered != null && $Object.hasOwnProperty.call(message, "filtered") && message.filtered !== false)
                    writer.uint32(/* id 6, wireType 0 =*/48).bool(message.filtered);
                if (message.call != null && $Object.hasOwnProperty.call(message, "call") && message.call !== "")
                    writer.uint32(/* id 7, wireType 2 =*/58).string(message.call);
                if (message.$unknowns != null && $Object.hasOwnProperty.call(message, "$unknowns"))
                    for (var i = 0; i < message.$unknowns.length; ++i)
                        writer.raw(message.$unknowns[i]);
                return writer;
            };
    
            /**
             * Decodes a RoomLine message from the specified reader or buffer.
             * @function decode
             * @memberof drift.RoomLine
             * @static
             * @param {$protobuf.Reader|Uint8Array} reader Reader or buffer to decode from
             * @param {number} [length] Message length if known beforehand
             * @returns {drift.RoomLine & drift.RoomLine.$Shape} RoomLine
             * @throws {Error} If the payload is not a reader or valid buffer
             * @throws {$protobuf.util.ProtocolError} If required fields are missing
             */
            RoomLine.decode = function (reader, length, _end, _depth, _target) {
                if (!(reader instanceof $Reader))
                    reader = $Reader.create(reader);
                if (_depth === $undefined)
                    _depth = 0;
                if (_depth > $Reader.recursionLimit)
                    throw $Error("max depth exceeded");
                var end, message, value;
                if (length === $undefined)
                    end = reader.len;
                else {
                    end = reader.pos + length;
                    if (end > reader.len)
                        throw $RangeError("index out of range");
                    length = reader.len;
                    reader.len = end;
                }
                message = _target || new $root.drift.RoomLine();
                while (reader.pos < end) {
                    var start = reader.pos;
                    var tag = reader.tag();
                    if (tag === _end) {
                        _end = $undefined;
                        break;
                    }
                    var wireType = tag & 7;
                    switch (tag >>>= 3) {
                    case 1: {
                            if (wireType !== 0)
                                break;
                            if (typeof (value = reader.uint64()) === "object" ? value.low || value.high : value !== 0)
                                message.id = value;
                            else
                                delete message.id;
                            continue;
                        }
                    case 2: {
                            if (wireType !== 0)
                                break;
                            if (typeof (value = reader.uint64()) === "object" ? value.low || value.high : value !== 0)
                                message.roomId = value;
                            else
                                delete message.roomId;
                            continue;
                        }
                    case 3: {
                            if (wireType !== 0)
                                break;
                            if (typeof (value = reader.uint64()) === "object" ? value.low || value.high : value !== 0)
                                message.senderId = value;
                            else
                                delete message.senderId;
                            continue;
                        }
                    case 4: {
                            if (wireType !== 2)
                                break;
                            if ((value = reader.stringVerify()).length)
                                message.name = value;
                            else
                                delete message.name;
                            continue;
                        }
                    case 5: {
                            if (wireType !== 2)
                                break;
                            if ((value = reader.stringVerify()).length)
                                message.content = value;
                            else
                                delete message.content;
                            continue;
                        }
                    case 6: {
                            if (wireType !== 0)
                                break;
                            if (value = reader.bool())
                                message.filtered = value;
                            else
                                delete message.filtered;
                            continue;
                        }
                    case 7: {
                            if (wireType !== 2)
                                break;
                            if ((value = reader.stringVerify()).length)
                                message.call = value;
                            else
                                delete message.call;
                            continue;
                        }
                    }
                    reader.skipType(wireType, _depth, tag);
                    if (!reader.discardUnknown) {
                        $util.makeProp(message, "$unknowns", false);
                        (message.$unknowns || (message.$unknowns = [])).push(reader.raw(start, reader.pos));
                    }
                }
                if (length !== $undefined) {
                    if (reader.pos !== end)
                        throw $RangeError("index out of range");
                    reader.len = length;
                }
                if (_end !== $undefined)
                    throw $Error("missing end group");
                return message;
            };
    
            /**
             * Gets the type url for RoomLine
             * @function getTypeUrl
             * @memberof drift.RoomLine
             * @static
             * @param {string} [prefix] Custom type url prefix, defaults to `"type.googleapis.com"`
             * @returns {string} The type url
             */
            RoomLine.getTypeUrl = function(prefix) {
                if (prefix === $undefined)
                    prefix = "type.googleapis.com";
                return prefix + "/drift.RoomLine";
            };
    
            return RoomLine;
        })();
    
        drift.Chat = (function() {
    
            /**
             * Properties of a Chat.
             * @typedef {Object} drift.Chat.$Properties
             * @property {number|Long|null} [roomId] Chat roomId
             * @property {string|null} [content] Chat content
             * @property {Array.<Uint8Array>} [$unknowns] Unknown fields preserved while decoding when enabled
             */
    
            /**
             * Properties of a Chat.
             * @memberof drift
             * @interface IChat
             * @augments drift.Chat.$Properties
             * @deprecated Use drift.Chat.$Properties instead.
             */
    
            /**
             * Shape of a Chat.
             * @typedef {drift.Chat.$Properties} drift.Chat.$Shape
             */
    
            /**
             * Constructs a new Chat.
             * @memberof drift
             * @classdesc Represents a Chat.
             * @constructor
             * @param {drift.Chat.$Properties=} [properties] Properties to set
             * @property {Array.<Uint8Array>} [$unknowns] Unknown fields preserved while decoding when enabled
             */
            var Chat = function (properties) {
                if (properties)
                    for (var keys = $Object.keys(properties), i = 0; i < keys.length; ++i)
                        if (properties[keys[i]] != null && keys[i] !== "__proto__")
                            this[keys[i]] = properties[keys[i]];
            };
    
            /**
             * Chat roomId.
             * @member {number|Long} roomId
             * @memberof drift.Chat
             * @instance
             */
            Chat.prototype.roomId = $util.Long ? $util.Long.fromBits(0,0,true) : 0;
    
            /**
             * Chat content.
             * @member {string} content
             * @memberof drift.Chat
             * @instance
             */
            Chat.prototype.content = "";
    
            /**
             * Encodes the specified Chat message. Does not implicitly {@link drift.Chat.verify|verify} messages.
             * @function encode
             * @memberof drift.Chat
             * @static
             * @param {drift.Chat.$Properties} message Chat message or plain object to encode
             * @param {$protobuf.Writer} [writer] Writer to encode to
             * @returns {$protobuf.Writer} Writer
             */
            Chat.encode = function (message, writer, _depth) {
                if (!writer)
                    writer = $Writer.create();
                if (_depth === $undefined)
                    _depth = 0;
                if (_depth > $util.recursionLimit)
                    throw $Error("max depth exceeded");
                if (message.roomId != null && $Object.hasOwnProperty.call(message, "roomId") && (typeof message.roomId === "object" ? message.roomId.low || message.roomId.high : message.roomId !== 0))
                    writer.uint32(/* id 1, wireType 0 =*/8).uint64(message.roomId);
                if (message.content != null && $Object.hasOwnProperty.call(message, "content") && message.content !== "")
                    writer.uint32(/* id 2, wireType 2 =*/18).string(message.content);
                if (message.$unknowns != null && $Object.hasOwnProperty.call(message, "$unknowns"))
                    for (var i = 0; i < message.$unknowns.length; ++i)
                        writer.raw(message.$unknowns[i]);
                return writer;
            };
    
            /**
             * Decodes a Chat message from the specified reader or buffer.
             * @function decode
             * @memberof drift.Chat
             * @static
             * @param {$protobuf.Reader|Uint8Array} reader Reader or buffer to decode from
             * @param {number} [length] Message length if known beforehand
             * @returns {drift.Chat & drift.Chat.$Shape} Chat
             * @throws {Error} If the payload is not a reader or valid buffer
             * @throws {$protobuf.util.ProtocolError} If required fields are missing
             */
            Chat.decode = function (reader, length, _end, _depth, _target) {
                if (!(reader instanceof $Reader))
                    reader = $Reader.create(reader);
                if (_depth === $undefined)
                    _depth = 0;
                if (_depth > $Reader.recursionLimit)
                    throw $Error("max depth exceeded");
                var end, message, value;
                if (length === $undefined)
                    end = reader.len;
                else {
                    end = reader.pos + length;
                    if (end > reader.len)
                        throw $RangeError("index out of range");
                    length = reader.len;
                    reader.len = end;
                }
                message = _target || new $root.drift.Chat();
                while (reader.pos < end) {
                    var start = reader.pos;
                    var tag = reader.tag();
                    if (tag === _end) {
                        _end = $undefined;
                        break;
                    }
                    var wireType = tag & 7;
                    switch (tag >>>= 3) {
                    case 1: {
                            if (wireType !== 0)
                                break;
                            if (typeof (value = reader.uint64()) === "object" ? value.low || value.high : value !== 0)
                                message.roomId = value;
                            else
                                delete message.roomId;
                            continue;
                        }
                    case 2: {
                            if (wireType !== 2)
                                break;
                            if ((value = reader.stringVerify()).length)
                                message.content = value;
                            else
                                delete message.content;
                            continue;
                        }
                    }
                    reader.skipType(wireType, _depth, tag);
                    if (!reader.discardUnknown) {
                        $util.makeProp(message, "$unknowns", false);
                        (message.$unknowns || (message.$unknowns = [])).push(reader.raw(start, reader.pos));
                    }
                }
                if (length !== $undefined) {
                    if (reader.pos !== end)
                        throw $RangeError("index out of range");
                    reader.len = length;
                }
                if (_end !== $undefined)
                    throw $Error("missing end group");
                return message;
            };
    
            /**
             * Gets the type url for Chat
             * @function getTypeUrl
             * @memberof drift.Chat
             * @static
             * @param {string} [prefix] Custom type url prefix, defaults to `"type.googleapis.com"`
             * @returns {string} The type url
             */
            Chat.getTypeUrl = function(prefix) {
                if (prefix === $undefined)
                    prefix = "type.googleapis.com";
                return prefix + "/drift.Chat";
            };
    
            return Chat;
        })();
    
        return drift;
    })();

    return $root;
});
